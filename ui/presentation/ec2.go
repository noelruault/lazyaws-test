package presentation

import (
	"github.com/noelruault/lazyaws/apps/aws"
)

// GetInstanceDisplayStrings renders one EC2 instance row (contract §2.16):
// status indicator, name tag, instance id, type, private IP.
func GetInstanceDisplayStrings(inst *aws.Instance) []string {
	name := inst.Name
	if name == "" {
		name = "(no name)"
	}
	return []string{
		StatusCell(inst.State, StatusStyleIcon),
		name,
		inst.ID,
		inst.InstanceType,
		inst.PrivateIP,
	}
}
