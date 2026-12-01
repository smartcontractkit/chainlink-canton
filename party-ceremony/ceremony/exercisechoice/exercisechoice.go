// Package exercisechoice exercises a choice on an existing contract as a
// decentralized party. It is the contract deploy ceremony without the DAR upload.
package exercisechoice

import (
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"

	"github.com/smartcontractkit/chainlink-canton/party-ceremony/ceremony/ops/ledger"

	"github.com/smartcontractkit/chainlink-deployments-framework/operations"
)

// ErrThresholdNotMet is returned by [ExerciseChoiceSequence] when fewer
// participants than the party's signing threshold have signed.
var ErrThresholdNotMet = errors.New("threshold not met: more participants must complete their step")

// ExerciseChoiceSequence orchestrates the exercise choice ceremony.
var ExerciseChoiceSequence = operations.NewSequence(
	"exercise-choice/canton-ceremony/exercise-choice",
	semver.MustParse("1.0.0"),
	"Exercise a choice through a decentralized party (verify → fetch participants → grant readAs → prepare → sign → execute)",
	func(b operations.Bundle, deps ledger.ContractDeployDeps, in ExerciseChoiceInput) (ExerciseChoiceOutput, error) {
		out := ExerciseChoiceOutput{
			State: CeremonyState{Phase: PhaseVerifyParty},
		}

		_, err := operations.ExecuteOperation(b, ledger.VerifyPartyOp, deps, ledger.VerifyPartyInput{
			DecentralizedPartyID: in.DecentralizedPartyID,
		})
		if err != nil {
			return out, fmt.Errorf("verify-party: %w", err)
		}

		out.State.Phase = PhaseFetchMembers
		fetchReport, err := operations.ExecuteOperation(b, ledger.FetchParticipantsOp, deps, ledger.FetchParticipantsInput{
			DecentralizedPartyID: in.DecentralizedPartyID,
			SynchronizerID:       in.SynchronizerID,
		})
		if err != nil {
			return out, fmt.Errorf("fetch-participants: %w", err)
		}
		participants := fetchReport.Output.Participants
		out.State.Participants = participants
		out.State.SignRequired = fetchReport.Output.SignaturesRequired()

		out.State.Phase = PhaseGrantRights
		for _, pid := range participants {
			if _, grantErr := operations.ExecuteOperation(b, ledger.GrantReadAsOp, deps, ledger.GrantPartyRightsInput{
				ParticipantID:        pid,
				DecentralizedPartyID: in.DecentralizedPartyID,
			}); grantErr != nil {
				deps.Logger.Infow("readAs grant pending", "participant", pid, "err", grantErr)
			}
		}
		out.State.Phase = PhasePrepare
		prepReport, err := operations.ExecuteSequence(b, prepareExerciseSequence, deps, ledger.PrepareExerciseInput{
			DecentralizedPartyID: in.DecentralizedPartyID,
			SynchronizerID:       in.SynchronizerID,
			PackageID:            in.PackageID,
			TemplateModule:       in.TemplateModule,
			TemplateEntity:       in.TemplateEntity,
			ContractID:           in.ContractID,
			Choice:               in.Choice,
			ChoiceArgument:       in.ChoiceArgument,
			DisclosedContracts:   in.DisclosedContracts,
		})
		if err != nil {
			return out, err
		}
		prep := prepReport.Output
		out.PreparedTransactionHash = prep.PreparedTransactionHash
		out.State.PreparedTxHash = prep.PreparedTransactionHash

		out.State.Phase = PhaseSigning
		expected := &ledger.ExpectedExercise{
			PackageID:      in.PackageID,
			TemplateModule: in.TemplateModule,
			TemplateEntity: in.TemplateEntity,
			ContractID:     in.ContractID,
			Choice:         in.Choice,
			ChoiceArgument: in.ChoiceArgument,
		}
		// Checked here too because operation errors reach the sequence as text only.
		if err := expected.Check(prep.PreparedTxB64); err != nil {
			return out, fmt.Errorf("sign-submission: %w", err)
		}
		runner, err := deps.AdminClient.GetParticipantUID(b.GetContext())
		if err != nil {
			return out, fmt.Errorf("sign-submission: getting participant UID: %w", err)
		}
		sigsB64, signed, err := ledger.CollectSignatures(b, deps, participants, out.State.SignRequired, runner, ledger.SignSubmissionInput{
			PreparedTransactionHash: prep.PreparedTransactionHash,
			PreparedTxB64:           prep.PreparedTxB64,
			KnownSigningKeysB64:     fetchReport.Output.PartySigningKeysB64,
			HashingSchemeVersion:    prep.HashingSchemeVersion,
			Expected:                expected,
		})
		out.State.Signed = signed
		if err != nil {
			return out, fmt.Errorf("sign-submission: %w", err)
		}
		if len(sigsB64) < out.State.SignRequired {
			return out, fmt.Errorf("%w: %d/%d required signatures",
				ErrThresholdNotMet, len(sigsB64), out.State.SignRequired)
		}

		out.State.Phase = PhaseExecute
		if err := grantActAs(b, deps, in.DecentralizedPartyID); err != nil {
			return out, err
		}
		executeReport, err := operations.ExecuteOperation(b, ledger.ExecuteSubmissionOp, deps, ledger.ExecuteSubmissionInput{
			DecentralizedPartyID: in.DecentralizedPartyID,
			PreparedTxB64:        prep.PreparedTxB64,
			SignaturesB64:        sigsB64,
			HashingSchemeVersion: prep.HashingSchemeVersion,
		})
		if err != nil {
			return out, fmt.Errorf("execute-submission: %w", err)
		}

		out.UpdateID = executeReport.Output.UpdateID
		out.CreatedContracts = executeReport.Output.CreatedContracts
		out.State.Phase = PhaseCompleted

		deps.Logger.Infow("Choice exercised",
			"choice", in.Choice,
			"update_id", out.UpdateID,
			"created", len(out.CreatedContracts),
		)

		return out, nil
	},
)

// prepareExerciseSequence is memoized as a whole, so only the run that prepares grants actAs.
var prepareExerciseSequence = operations.NewSequence(
	"exercise-choice/canton-ceremony/prepare-exercise",
	semver.MustParse("1.0.0"),
	"Grant the connected user actAs, then prepare the exercise",
	func(b operations.Bundle, deps ledger.ContractDeployDeps, in ledger.PrepareExerciseInput) (ledger.PrepareSubmissionOutput, error) {
		if err := grantActAs(b, deps, in.DecentralizedPartyID); err != nil {
			return ledger.PrepareSubmissionOutput{}, err
		}
		r, err := operations.ExecuteOperation(b, ledger.PrepareExerciseOp, deps, in)
		if err != nil {
			return ledger.PrepareSubmissionOutput{}, fmt.Errorf("prepare-exercise: %w", err)
		}

		return r.Output, nil
	},
)

// grantActAs grants actAs to this run's user only.
func grantActAs(b operations.Bundle, deps ledger.ContractDeployDeps, partyID string) error {
	if deps.UserID == "" {
		return nil
	}
	uid, err := deps.AdminClient.GetParticipantUID(b.GetContext())
	if err != nil {
		return fmt.Errorf("grant-act-as: getting participant UID: %w", err)
	}
	if _, err := operations.ExecuteOperation(b, ledger.GrantActAsOp, deps, ledger.GrantPartyRightsInput{
		ParticipantID:        uid,
		DecentralizedPartyID: partyID,
	}); err != nil {
		return fmt.Errorf("grant-act-as: %w", err)
	}

	return nil
}
