package aws

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	aastypes "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling/types"
)

// ecsServiceNamespace is the Application Auto Scaling namespace for ECS
// service scalable targets (resource id "service/<cluster>/<service>").
const ecsServiceNamespace = aastypes.ServiceNamespaceEcs

// ECSServiceAutoScaling captures a service's registered scalable target
// (min/max desired count) and its scaling policies, read-only for v1.
type ECSServiceAutoScaling struct {
	MinCapacity int32
	MaxCapacity int32
	Policies    []ECSScalingPolicy
}

// ECSScalingPolicy is one Application Auto Scaling policy attached to an ECS
// service's scalable target — target tracking or step scaling (predictive
// scaling is ECS-eligible but rare enough to fold into the generic Type field
// rather than model separately).
type ECSScalingPolicy struct {
	Name                 string
	Type                 string // TargetTrackingScaling, StepScaling, PredictiveScaling
	TargetMetric         string // predefined metric type, or "custom metric"; empty for step policies
	TargetValue          float64
	ScaleInCooldownSecs  int32
	ScaleOutCooldownSecs int32
	StepAdjustments      int // count of step adjustments, for StepScaling policies
}

// GetECSServiceAutoScaling returns the scalable target and scaling policies
// registered for an ECS service, or nil, nil if no scalable target is
// registered (not an error — most ECS services don't use Application Auto
// Scaling). Scheduled actions are a separate DescribeScheduledActions call
// and aren't fetched here (ponytail: add if a future ticket needs them).
func (c *Client) GetECSServiceAutoScaling(ctx context.Context, clusterName, serviceName string) (*ECSServiceAutoScaling, error) {
	if c.ApplicationAutoScaling == nil {
		return nil, fmt.Errorf("Application Auto Scaling client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	resourceID := fmt.Sprintf("service/%s/%s", clusterName, serviceName)

	targets, err := c.ApplicationAutoScaling.DescribeScalableTargets(ctx, &applicationautoscaling.DescribeScalableTargetsInput{
		ServiceNamespace: ecsServiceNamespace,
		ResourceIds:      []string{resourceID},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe scalable targets: %w", err)
	}
	if len(targets.ScalableTargets) == 0 {
		return nil, nil
	}
	target := targets.ScalableTargets[0]

	policiesOut, err := c.ApplicationAutoScaling.DescribeScalingPolicies(ctx, &applicationautoscaling.DescribeScalingPoliciesInput{
		ServiceNamespace: ecsServiceNamespace,
		ResourceId:       &resourceID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe scaling policies: %w", err)
	}

	result := &ECSServiceAutoScaling{
		MinCapacity: getInt32Value(target.MinCapacity),
		MaxCapacity: getInt32Value(target.MaxCapacity),
	}
	for _, p := range policiesOut.ScalingPolicies {
		result.Policies = append(result.Policies, toECSScalingPolicy(p))
	}
	return result, nil
}

func toECSScalingPolicy(p aastypes.ScalingPolicy) ECSScalingPolicy {
	policy := ECSScalingPolicy{
		Name: getString(p.PolicyName),
		Type: string(p.PolicyType),
	}
	if cfg := p.TargetTrackingScalingPolicyConfiguration; cfg != nil {
		policy.TargetValue = getFloat64Value(cfg.TargetValue)
		policy.ScaleInCooldownSecs = getInt32Value(cfg.ScaleInCooldown)
		policy.ScaleOutCooldownSecs = getInt32Value(cfg.ScaleOutCooldown)
		switch {
		case cfg.PredefinedMetricSpecification != nil:
			policy.TargetMetric = string(cfg.PredefinedMetricSpecification.PredefinedMetricType)
		case cfg.CustomizedMetricSpecification != nil:
			policy.TargetMetric = "custom metric"
		}
	}
	if cfg := p.StepScalingPolicyConfiguration; cfg != nil {
		policy.ScaleOutCooldownSecs = getInt32Value(cfg.Cooldown)
		policy.StepAdjustments = len(cfg.StepAdjustments)
	}
	return policy
}

func getFloat64Value(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
