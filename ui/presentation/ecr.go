package presentation

import (
	"github.com/noelruault/lazyaws/apps/aws"
)

// GetECRRepositoryDisplayStrings renders one ECR repository row (contract §2.16):
// name, tag mutability, scan-on-push.
func GetECRRepositoryDisplayStrings(r *aws.ECRRepository) []string {
	mutability := r.TagMutability
	if mutability == "" {
		mutability = "-"
	}
	scanOnPush := "off"
	if r.ScanOnPush {
		scanOnPush = "on"
	}
	return []string{r.Name, mutability, scanOnPush}
}
