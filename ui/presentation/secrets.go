package presentation

import "github.com/noelruault/lazyaws/apps/aws"

// GetSecretDisplayStrings renders one secret row (contract §2.16): name,
// rotation status, deletion status. Never touches the secret value.
func GetSecretDisplayStrings(s *aws.SecretSummary) []string {
	rotation := "off"
	if s.RotationEnabled {
		rotation = "on"
	}
	status := "-"
	if s.DeletedDate != nil {
		status = "pending deletion"
	}
	return []string{s.Name, rotation, status}
}
