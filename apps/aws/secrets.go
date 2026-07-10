package aws

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	secretsmanagertypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// SecretSummary represents a secret list entry.
type SecretSummary struct {
	Name            string
	Arn             string
	Description     string
	CreatedAt       *time.Time
	LastChanged     *time.Time
	LastAccessed    *time.Time
	RotationEnabled bool
	NextRotation    *time.Time
	PrimaryRegion   string
	Tags            []secretsmanagertypes.Tag
	HasReplication  bool
	OwningService   string
	KMSKeyID        string
	LastRotated     *time.Time
	DeletedDate     *time.Time
}

// SecretDetails holds full secret info including value (string only for now).
type SecretDetails struct {
	SecretSummary
	ValueString string
	Versions    []secretsmanagertypes.SecretVersionsListEntry
	Replication []secretsmanagertypes.ReplicationStatusType
	Rotation    *secretsmanagertypes.RotationRulesType
	RotationARN string
	RawJSON     string
	// ResourcePolicy is the raw JSON resource-based policy attached to the
	// secret ("" when none is set), fetched best-effort alongside DescribeSecret.
	ResourcePolicy string
}

func (c *Client) ListSecrets(ctx context.Context, includeDeleted bool) ([]SecretSummary, error) {
	if c.Secrets == nil {
		return nil, fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var items []SecretSummary
	var nextToken *string
	for {
		out, err := c.Secrets.ListSecrets(ctx, &secretsmanager.ListSecretsInput{
			NextToken:              nextToken,
			IncludePlannedDeletion: aws.Bool(includeDeleted),
		})
		if err != nil {
			return nil, err
		}
		for _, s := range out.SecretList {
			item := SecretSummary{
				Name:            getString(s.Name),
				Arn:             getString(s.ARN),
				Description:     getString(s.Description),
				CreatedAt:       s.CreatedDate,
				LastChanged:     s.LastChangedDate,
				LastAccessed:    s.LastAccessedDate,
				RotationEnabled: s.RotationEnabled != nil && *s.RotationEnabled,
				NextRotation:    s.NextRotationDate,
				PrimaryRegion:   getString(s.PrimaryRegion),
				Tags:            s.Tags,
				OwningService:   getString(s.OwningService),
				KMSKeyID:        getString(s.KmsKeyId),
				LastRotated:     s.LastRotatedDate,
				DeletedDate:     s.DeletedDate,
			}
			items = append(items, item)
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return items, nil
}

// GetSecretDetails fetches secret metadata, rotation, versions, replication, tags.
// The plaintext value is fetched separately via GetSecretValueString so viewing
// details never emits a GetSecretValue CloudTrail data event.
func (c *Client) GetSecretDetails(ctx context.Context, name string) (*SecretDetails, error) {
	if c.Secrets == nil {
		return nil, fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	desc, err := c.Secrets.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(name)})
	if err != nil {
		return nil, err
	}

	// versions (best-effort; the sort tolerates empty)
	var versions []secretsmanagertypes.SecretVersionsListEntry
	versOut, versErr := c.Secrets.ListSecretVersionIds(ctx, &secretsmanager.ListSecretVersionIdsInput{SecretId: aws.String(name), IncludeDeprecated: aws.Bool(true)})
	if versErr == nil && versOut != nil {
		versions = versOut.Versions
	}
	sort.Slice(versions, func(i, j int) bool {
		if versions[i].CreatedDate == nil {
			return false
		}
		if versions[j].CreatedDate == nil {
			return true
		}
		return versions[i].CreatedDate.After(*versions[j].CreatedDate)
	})

	details := &SecretDetails{
		SecretSummary: SecretSummary{
			Name:            getString(desc.Name),
			Arn:             getString(desc.ARN),
			Description:     getString(desc.Description),
			CreatedAt:       desc.CreatedDate,
			LastChanged:     desc.LastChangedDate,
			LastAccessed:    desc.LastAccessedDate,
			RotationEnabled: desc.RotationEnabled != nil && *desc.RotationEnabled,
			NextRotation:    desc.NextRotationDate,
			PrimaryRegion:   getString(desc.PrimaryRegion),
			Tags:            desc.Tags,
			OwningService:   getString(desc.OwningService),
			KMSKeyID:        getString(desc.KmsKeyId),
			LastRotated:     desc.LastRotatedDate,
			DeletedDate:     desc.DeletedDate,
		},
		Versions:    versions,
		Replication: desc.ReplicationStatus,
		Rotation:    desc.RotationRules,
		RotationARN: getString(desc.RotationLambdaARN),
	}
	if len(desc.ReplicationStatus) > 0 {
		details.HasReplication = true
	}

	// resource policy (best-effort, same tolerance as versions above: a
	// secret with no attached policy isn't an error worth failing the whole
	// details fetch over).
	policyOut, policyErr := c.Secrets.GetResourcePolicy(ctx, &secretsmanager.GetResourcePolicyInput{SecretId: aws.String(name)})
	if policyErr == nil && policyOut != nil {
		details.ResourcePolicy = getString(policyOut.ResourcePolicy)
	}

	return details, nil
}

// RotateSecret triggers an immediate manual rotation.
func (c *Client) RotateSecret(ctx context.Context, name string) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	_, err := c.Secrets.RotateSecret(ctx, &secretsmanager.RotateSecretInput{
		SecretId:          aws.String(name),
		RotateImmediately: aws.Bool(true),
	})
	return err
}

// DeleteSecret schedules the secret for deletion after recoveryWindowDays
// (7-30). Pass 0 to use AWS's own default (30 days).
func (c *Client) DeleteSecret(ctx context.Context, name string, recoveryWindowDays int64) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	input := &secretsmanager.DeleteSecretInput{SecretId: aws.String(name)}
	if recoveryWindowDays > 0 {
		input.RecoveryWindowInDays = aws.Int64(recoveryWindowDays)
	}
	_, err := c.Secrets.DeleteSecret(ctx, input)
	return err
}

// RestoreSecret cancels a pending deletion, undoing DeleteSecret.
func (c *Client) RestoreSecret(ctx context.Context, name string) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	_, err := c.Secrets.RestoreSecret(ctx, &secretsmanager.RestoreSecretInput{SecretId: aws.String(name)})
	return err
}

// ReplicateSecretToRegions adds replica regions for an existing secret.
func (c *Client) ReplicateSecretToRegions(ctx context.Context, name string, regions []string) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	addRegions := make([]secretsmanagertypes.ReplicaRegionType, len(regions))
	for i, r := range regions {
		addRegions[i] = secretsmanagertypes.ReplicaRegionType{Region: aws.String(r)}
	}
	_, err := c.Secrets.ReplicateSecretToRegions(ctx, &secretsmanager.ReplicateSecretToRegionsInput{
		SecretId:          aws.String(name),
		AddReplicaRegions: addRegions,
	})
	return err
}

// RemoveSecretReplicaRegions removes replica regions from an existing secret.
func (c *Client) RemoveSecretReplicaRegions(ctx context.Context, name string, regions []string) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	_, err := c.Secrets.RemoveRegionsFromReplication(ctx, &secretsmanager.RemoveRegionsFromReplicationInput{
		SecretId:             aws.String(name),
		RemoveReplicaRegions: regions,
	})
	return err
}

// ConfigureSecretRotation sets (or updates) the automatic rotation schedule
// for a secret without triggering an immediate rotation (RotateImmediately:
// false) — distinct from RotateSecret, which always rotates now.
func (c *Client) ConfigureSecretRotation(ctx context.Context, name, lambdaARN string, days int32) error {
	if c.Secrets == nil {
		return fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	_, err := c.Secrets.RotateSecret(ctx, &secretsmanager.RotateSecretInput{
		SecretId:          aws.String(name),
		RotateImmediately: aws.Bool(false),
		RotationLambdaARN: aws.String(lambdaARN),
		RotationRules:     &secretsmanagertypes.RotationRulesType{AutomaticallyAfterDays: aws.Int64(int64(days))},
	})
	return err
}

// GetSecretValueString fetches the plaintext secret value, deferred to the
// moment the user reveals it. Returns the raw string and, when the value is
// JSON, a pretty-printed rendering.
func (c *Client) GetSecretValueString(ctx context.Context, name string) (value string, prettyJSON string, err error) {
	if c.Secrets == nil {
		return "", "", fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	valOut, err := c.Secrets.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(name)})
	if err != nil {
		return "", "", err
	}
	if valOut.SecretString != nil {
		value = *valOut.SecretString
		// pretty JSON if possible
		var anyJSON interface{}
		if err := json.Unmarshal([]byte(value), &anyJSON); err == nil {
			pretty, _ := json.MarshalIndent(anyJSON, "", "  ")
			prettyJSON = string(pretty)
		}
	}
	return value, prettyJSON, nil
}
