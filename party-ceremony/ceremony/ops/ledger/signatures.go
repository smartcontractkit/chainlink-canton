package ledger

import (
	"slices"

	"github.com/smartcontractkit/chainlink-deployments-framework/operations"
)

// CollectSignatures returns up to required signatures, in participant order,
// and the participants that made them. Other participants' signatures come
// from the cache. The runner signs only when those fall short, so a resume
// after submission rebuilds the same list and reuses the cached execute.
func CollectSignatures(
	b operations.Bundle,
	deps ContractDeployDeps,
	participants []string,
	required int,
	runner string,
	in SignSubmissionInput,
) (sigsB64, signed []string, err error) {
	byParticipant := make(map[string]string, required)
	sign := func(pid string) error {
		in.ParticipantID = pid
		r, err := operations.ExecuteOperation(b, SignSubmissionOp, deps, in)
		if err != nil {
			return err
		}
		byParticipant[pid] = r.Output.SignatureB64

		return nil
	}

	for _, pid := range participants {
		if pid == runner || len(byParticipant) == required {
			continue
		}
		if err := sign(pid); err != nil {
			deps.Logger.Infow("Signing pending", "participant", pid, "err", err)
		}
	}
	if len(byParticipant) < required && slices.Contains(participants, runner) {
		err = sign(runner)
	}

	for _, pid := range participants {
		if sig, ok := byParticipant[pid]; ok {
			sigsB64 = append(sigsB64, sig)
			signed = append(signed, pid)
		}
	}

	return sigsB64, signed, err
}
