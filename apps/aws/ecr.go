package aws

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrTypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

// ECRRepository contains repository metadata and policies.
type ECRRepository struct {
	Name               string
	Arn                string
	URI                string
	RegistryID         string
	CreatedAt          *time.Time
	ScanOnPush         bool
	TagMutability      string
	EncryptionType     string
	KMSKey             string
	PolicyText         string
	LifecyclePolicy    string
	LifecycleEvaluated *time.Time
}

// ECRImage represents a container image in ECR.
type ECRImage struct {
	RepoName     string
	RegistryID   string
	Digest       string
	Tags         []string
	SizeBytes    int64
	PushedAt     *time.Time
	ManifestType string
	ArtifactType string
	Severity     map[string]int32
}

// ECRScanFinding represents a single scan finding.
type ECRScanFinding struct {
	Name        string
	Severity    string
	Description string
	URI         string
	Attributes  map[string]string
}

// ECRScanResult captures scan status and findings.
type ECRScanResult struct {
	Status           string
	Description      string
	CompletedAt      *time.Time
	DBUpdatedAt      *time.Time
	SeverityCount    map[string]int32
	Findings         []ECRScanFinding
	EnhancedFindings []ECREnhancedFinding
}

// ECREnhancedFinding is an Amazon Inspector v2 finding attached to an
// enhanced-scanned image — typed CVSS score, fix availability, and
// vulnerable-package file paths, unlike the legacy Attributes-map findings
// basic scanning returns.
type ECREnhancedFinding struct {
	Title              string
	Severity           string
	CVSSScore          float64
	FixAvailable       string // YES, NO, PARTIAL, or "" (unknown)
	VulnerablePackages []string
}

// ECRLifecyclePolicyPreviewImage is one image the previewed policy would act on.
type ECRLifecyclePolicyPreviewImage struct {
	Tags   []string
	Digest string
	Action string
}

// ECRLifecyclePolicyPreview is the result of a dry-run lifecycle policy check.
type ECRLifecyclePolicyPreview struct {
	Status             string
	ExpiringImageCount int32
	ExpiringImages     []ECRLifecyclePolicyPreviewImage
}

// ListECRRepositoriesDetailed returns repository metadata with optional policy/lifecycle data.
func (c *Client) ListECRRepositoriesDetailed(ctx context.Context) ([]ECRRepository, error) {
	if c.ECR == nil {
		return nil, fmt.Errorf("ECR client not initialized")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var repos []ECRRepository
	var nextToken *string
	for {
		out, err := c.ECR.DescribeRepositories(ctx, &ecr.DescribeRepositoriesInput{NextToken: nextToken})
		if err != nil {
			return nil, fmt.Errorf("describe repositories: %w", err)
		}
		for _, r := range out.Repositories {
			repo := ECRRepository{
				Name:          getString(r.RepositoryName),
				Arn:           getString(r.RepositoryArn),
				URI:           getString(r.RepositoryUri),
				RegistryID:    getString(r.RegistryId),
				CreatedAt:     r.CreatedAt,
				TagMutability: string(r.ImageTagMutability),
			}
			if r.ImageScanningConfiguration != nil {
				repo.ScanOnPush = r.ImageScanningConfiguration.ScanOnPush
			}
			if r.EncryptionConfiguration != nil {
				repo.EncryptionType = string(r.EncryptionConfiguration.EncryptionType)
				repo.KMSKey = getString(r.EncryptionConfiguration.KmsKey)
			}

			// Policy (best-effort)
			pol, err := c.ECR.GetRepositoryPolicy(ctx, &ecr.GetRepositoryPolicyInput{RepositoryName: r.RepositoryName})
			if err == nil && pol.PolicyText != nil {
				repo.PolicyText = *pol.PolicyText
			}

			// Lifecycle (best-effort)
			lc, err := c.ECR.GetLifecyclePolicy(ctx, &ecr.GetLifecyclePolicyInput{RepositoryName: r.RepositoryName})
			if err == nil {
				if lc.LifecyclePolicyText != nil {
					repo.LifecyclePolicy = *lc.LifecyclePolicyText
				}
				repo.LifecycleEvaluated = lc.LastEvaluatedAt
			}

			repos = append(repos, repo)
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return repos, nil
}

// ListECRImages returns images for a repository.
func (c *Client) ListECRImages(ctx context.Context, repoName string) ([]ECRImage, error) {
	if c.ECR == nil {
		return nil, fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var images []ECRImage
	var nextToken *string
	for {
		out, err := c.ECR.DescribeImages(ctx, &ecr.DescribeImagesInput{
			RepositoryName: aws.String(repoName),
			NextToken:      nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("describe images: %w", err)
		}
		for _, img := range out.ImageDetails {
			item := ECRImage{
				RepoName:     repoName,
				RegistryID:   getString(img.RegistryId),
				Digest:       getString(img.ImageDigest),
				Tags:         img.ImageTags,
				SizeBytes:    getInt64Value(img.ImageSizeInBytes),
				PushedAt:     img.ImagePushedAt,
				ManifestType: getString(img.ImageManifestMediaType),
				ArtifactType: getString(img.ArtifactMediaType),
			}
			if img.ImageScanFindingsSummary != nil && img.ImageScanFindingsSummary.FindingSeverityCounts != nil {
				item.Severity = img.ImageScanFindingsSummary.FindingSeverityCounts
			}
			images = append(images, item)
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	// newest first
	sort.Slice(images, func(i, j int) bool {
		if images[i].PushedAt == nil {
			return false
		}
		if images[j].PushedAt == nil {
			return true
		}
		return images[i].PushedAt.After(*images[j].PushedAt)
	})

	return images, nil
}

// chooseBestTag picks the most stable/unique tag for an image digest.
// No semver, no external deps.
func chooseBestTag(tags []string) string {
	if len(tags) == 0 {
		return ""
	}

	// Tags we want to avoid because they point to multiple digests over time
	avoidable := map[string]bool{
		"latest":     true,
		"staging":    true,
		"production": true,
		"prod":       true,
		"dev":        true,
		"test":       true,
		"edge":       true,
		"canary":     true,
	}

	// 1. Pick the first "stable-ish" tag (numbers/dots/hyphens)
	var stable []string
	for _, t := range tags {
		if avoidable[strings.ToLower(t)] {
			continue
		}
		// heuristic: version-ish or release-ish strings
		if strings.ContainsAny(t, "0123456789.") {
			stable = append(stable, t)
		}
	}

	// Prefer stable-looking tag
	if len(stable) > 0 {
		return stable[0]
	}

	// 2. Pick any tag that is not in avoid list
	for _, t := range tags {
		if !avoidable[strings.ToLower(t)] {
			return t
		}
	}

	// 3. Fallback — forced to pick something
	return tags[0]
}

// GetECRImageScan retrieves scan findings for an image digest.
// ECR scans are tied to tags, so we resolve the tag first.
func (c *Client) GetECRImageScan(ctx context.Context, repoName, digest string) (*ECRScanResult, error) {
	if c.ECR == nil {
		return nil, fmt.Errorf("ECR client not initialized")
	}

	// Ensure we have a timeout
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	// 1. Resolve tags for the digest
	descOut, err := c.ECR.DescribeImages(ctx, &ecr.DescribeImagesInput{
		RepositoryName: aws.String(repoName),
		ImageIds: []ecrTypes.ImageIdentifier{
			{ImageDigest: aws.String(digest)},
		},
	})
	if err != nil || len(descOut.ImageDetails) == 0 {
		return nil, fmt.Errorf("describe image: %w", err)
	}

	details := descOut.ImageDetails[0]
	if len(details.ImageTags) == 0 {
		return nil, fmt.Errorf("image %s has no tag; cannot fetch scan", digest)
	}

	// Choose best tag (maybe a bit overengineered)
	tag := chooseBestTag(details.ImageTags)

	// 2. Retrieve scan findings
	out, err := c.ECR.DescribeImageScanFindings(ctx, &ecr.DescribeImageScanFindingsInput{
		RepositoryName: aws.String(repoName),
		ImageId: &ecrTypes.ImageIdentifier{
			ImageTag: aws.String(tag),
		},
	})
	if err != nil {
		// Provide a friendly explanation for common cause
		if strings.Contains(err.Error(), "ScanNotFoundException") {
			return nil, fmt.Errorf("no scan exists for tag %q; trigger a scan first", tag)
		}
		return nil, err
	}

	// 3. Build result
	res := &ECRScanResult{
		SeverityCount: map[string]int32{},
	}

	if out.ImageScanStatus != nil {
		res.Status = string(out.ImageScanStatus.Status)
		res.Description = getString(out.ImageScanStatus.Description)
	}

	if out.ImageScanFindings != nil {
		res.CompletedAt = out.ImageScanFindings.ImageScanCompletedAt
		res.DBUpdatedAt = out.ImageScanFindings.VulnerabilitySourceUpdatedAt

		// Severity map
		maps.Copy(res.SeverityCount, out.ImageScanFindings.FindingSeverityCounts)

		// Limit findings
		findings := out.ImageScanFindings.Findings
		if len(findings) > 10 {
			findings = findings[:10]
		}

		for _, f := range findings {
			fd := ECRScanFinding{
				Name:        getString(f.Name),
				Severity:    string(f.Severity),
				Description: getString(f.Description),
				URI:         getString(f.Uri),
				Attributes:  map[string]string{},
			}
			for _, attr := range f.Attributes {
				if attr.Key != nil && attr.Value != nil {
					fd.Attributes[*attr.Key] = *attr.Value
				}
			}
			res.Findings = append(res.Findings, fd)
		}

		enhanced := out.ImageScanFindings.EnhancedFindings
		if len(enhanced) > 10 {
			enhanced = enhanced[:10]
		}
		for _, ef := range enhanced {
			finding := ECREnhancedFinding{
				Title:        getString(ef.Title),
				Severity:     getString(ef.Severity),
				FixAvailable: getString(ef.FixAvailable),
				CVSSScore:    ef.Score,
			}
			if ef.PackageVulnerabilityDetails != nil {
				if len(ef.PackageVulnerabilityDetails.Cvss) > 0 {
					finding.CVSSScore = ef.PackageVulnerabilityDetails.Cvss[0].BaseScore
				}
				for _, pkg := range ef.PackageVulnerabilityDetails.VulnerablePackages {
					name := getString(pkg.Name)
					if path := getString(pkg.FilePath); path != "" {
						name = fmt.Sprintf("%s (%s)", name, path)
					}
					finding.VulnerablePackages = append(finding.VulnerablePackages, name)
				}
			}
			res.EnhancedFindings = append(res.EnhancedFindings, finding)
		}
	}

	return res, nil
}

// PreviewLifecyclePolicy runs ECR's async dry-run lifecycle policy check: start
// the preview job, then poll until it leaves IN_PROGRESS. Passing an empty
// policyText previews the repository's currently saved policy. Mutates nothing.
func (c *Client) PreviewLifecyclePolicy(ctx context.Context, repoName, policyText string) (*ECRLifecyclePolicyPreview, error) {
	if c.ECR == nil {
		return nil, fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}

	startInput := &ecr.StartLifecyclePolicyPreviewInput{RepositoryName: aws.String(repoName)}
	if policyText != "" {
		startInput.LifecyclePolicyText = aws.String(policyText)
	}
	if _, err := c.ECR.StartLifecyclePolicyPreview(ctx, startInput); err != nil {
		return nil, fmt.Errorf("start lifecycle policy preview: %w", err)
	}

	var out *ecr.GetLifecyclePolicyPreviewOutput
	for {
		var err error
		out, err = c.ECR.GetLifecyclePolicyPreview(ctx, &ecr.GetLifecyclePolicyPreviewInput{RepositoryName: aws.String(repoName)})
		if err != nil {
			return nil, fmt.Errorf("get lifecycle policy preview: %w", err)
		}
		if out.Status != ecrTypes.LifecyclePolicyPreviewStatusInProgress {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}

	result := &ECRLifecyclePolicyPreview{Status: string(out.Status)}
	if out.Summary != nil && out.Summary.ExpiringImageTotalCount != nil {
		result.ExpiringImageCount = *out.Summary.ExpiringImageTotalCount
	}
	for _, r := range out.PreviewResults {
		if r.Action == nil || r.Action.Type != ecrTypes.ImageActionTypeExpire {
			continue
		}
		result.ExpiringImages = append(result.ExpiringImages, ECRLifecyclePolicyPreviewImage{
			Tags:   r.ImageTags,
			Digest: getString(r.ImageDigest),
			Action: string(r.Action.Type),
		})
	}
	return result, nil
}

// PutECRLifecyclePolicy creates or replaces the repository's lifecycle policy.
func (c *Client) PutECRLifecyclePolicy(ctx context.Context, repoName, policyText string) error {
	if c.ECR == nil {
		return fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	_, err := c.ECR.PutLifecyclePolicy(ctx, &ecr.PutLifecyclePolicyInput{
		RepositoryName:      aws.String(repoName),
		LifecyclePolicyText: aws.String(policyText),
	})
	if err != nil {
		return fmt.Errorf("put lifecycle policy: %w", err)
	}
	return nil
}

// DeleteECRRepository deletes a repository. Force must be true if the
// repository still holds images (AWS refuses non-empty deletes otherwise).
func (c *Client) DeleteECRRepository(ctx context.Context, repoName string, force bool) error {
	if c.ECR == nil {
		return fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	_, err := c.ECR.DeleteRepository(ctx, &ecr.DeleteRepositoryInput{
		RepositoryName: aws.String(repoName),
		Force:          force,
	})
	if err != nil {
		return fmt.Errorf("delete repository: %w", err)
	}
	return nil
}

// DeleteECRImage deletes a single image by digest.
func (c *Client) DeleteECRImage(ctx context.Context, repoName, digest string) error {
	if c.ECR == nil {
		return fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	out, err := c.ECR.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
		RepositoryName: aws.String(repoName),
		ImageIds:       []ecrTypes.ImageIdentifier{{ImageDigest: aws.String(digest)}},
	})
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	if len(out.Failures) > 0 {
		return fmt.Errorf("delete image failed: %s", getString(out.Failures[0].FailureReason))
	}
	return nil
}

// SetImageTagMutability toggles tag mutability on a repository.
func (c *Client) SetImageTagMutability(ctx context.Context, repoName string, immutable bool) error {
	if c.ECR == nil {
		return fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	tagMutability := ecrTypes.ImageTagMutabilityMutable
	if immutable {
		tagMutability = ecrTypes.ImageTagMutabilityImmutable
	}
	_, err := c.ECR.PutImageTagMutability(ctx, &ecr.PutImageTagMutabilityInput{
		RepositoryName:     aws.String(repoName),
		ImageTagMutability: tagMutability,
	})
	if err != nil {
		return fmt.Errorf("set image tag mutability: %w", err)
	}
	return nil
}

// SetScanOnPush toggles scan-on-push for a repository.
func (c *Client) SetScanOnPush(ctx context.Context, repoName string, enable bool) error {
	if c.ECR == nil {
		return fmt.Errorf("ECR client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	_, err := c.ECR.PutImageScanningConfiguration(ctx, &ecr.PutImageScanningConfigurationInput{
		RepositoryName: aws.String(repoName),
		ImageScanningConfiguration: &ecrTypes.ImageScanningConfiguration{
			ScanOnPush: enable,
		},
	})
	if err != nil {
		return fmt.Errorf("set scan on push: %w", err)
	}
	return nil
}

func getInt64Value(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
