package ui

import (
	"strings"
	"testing"

	"github.com/noelruault/lazyaws/apps/aws"
)

func TestFormatS3ConfigNilPublicAccessBlock(t *testing.T) {
	out := formatS3Config("my-bucket", "Enabled", "eu-west-1", nil, nil, nil, nil, nil, nil, nil, "computing…")
	if !strings.Contains(out, "Block Public Access:\nnot configured") {
		t.Errorf("formatS3Config with nil PAB should report not configured, got: %q", out)
	}
	if !strings.Contains(out, "Size") || !strings.Contains(out, "computing…") {
		t.Errorf("formatS3Config should include the size placeholder, got: %q", out)
	}
	if !strings.Contains(out, "Event Notifications:\nnot configured") {
		t.Errorf("formatS3Config with nil notifications should report not configured, got: %q", out)
	}
}

func TestFormatS3ConfigWithPublicAccessBlock(t *testing.T) {
	pab := &aws.PublicAccessBlock{BlockPublicAcls: true, IgnorePublicAcls: true, BlockPublicPolicy: false, RestrictPublicBuckets: false}
	out := formatS3Config("my-bucket", "Disabled", "us-east-1", pab, nil, nil, nil, nil, nil, nil, "1.0 KiB (3 objects)")
	if !strings.Contains(out, "Block public ACLs: true") {
		t.Errorf("formatS3Config should surface BlockPublicAcls, got: %q", out)
	}
	if !strings.Contains(out, "Block public policy: false") {
		t.Errorf("formatS3Config should surface BlockPublicPolicy, got: %q", out)
	}
}

func TestFormatS3PolicyEmpty(t *testing.T) {
	if got := formatS3Policy(""); got != "no policy\n" {
		t.Errorf("formatS3Policy(\"\") = %q, want no-policy message", got)
	}
}

func TestFormatS3PolicyPrettyPrints(t *testing.T) {
	got := formatS3Policy(`{"Version":"2012-10-17","Statement":[]}`)
	if !strings.Contains(got, "\"Version\": \"2012-10-17\"") {
		t.Errorf("formatS3Policy should pretty-print JSON, got: %q", got)
	}
}

func TestFormatS3PolicyInvalidJSONFallsBack(t *testing.T) {
	if got := formatS3Policy("not json"); got != "not json\n" {
		t.Errorf("formatS3Policy should fall back to raw text on invalid JSON, got: %q", got)
	}
}

func TestFormatS3ConfigMultipartUploads(t *testing.T) {
	uploads := []aws.S3MultipartUpload{
		{Key: "file.zip", UploadID: "abc123", Initiated: "2026-01-15 10:30:00", StorageClass: "STANDARD"},
	}
	out := formatS3Config("my-bucket", "Enabled", "us-east-1", nil, nil, nil, nil, uploads, nil, nil, "1 KiB (1 objects)")
	if !strings.Contains(out, "Multipart Uploads:") {
		t.Errorf("formatS3Config should include Multipart Uploads section, got: %q", out)
	}
	if !strings.Contains(out, "file.zip") {
		t.Errorf("formatS3Config should display the upload key, got: %q", out)
	}
	if !strings.Contains(out, "abc123") {
		t.Errorf("formatS3Config should display the upload ID, got: %q", out)
	}
}

func TestFormatS3ConfigNoMultipartUploads(t *testing.T) {
	out := formatS3Config("my-bucket", "Enabled", "us-east-1", nil, nil, nil, nil, nil, nil, nil, "1 KiB (1 objects)")
	if !strings.Contains(out, "Multipart Uploads:\nnone") {
		t.Errorf("formatS3Config with no uploads should report none, got: %q", out)
	}
}

func TestFormatS3ConfigNilEncryption(t *testing.T) {
	out := formatS3Config("my-bucket", "Enabled", "us-east-1", nil, nil, nil, nil, nil, nil, nil, "1 KiB")
	if !strings.Contains(out, "Server-Side Encryption:\nnot configured (default AWS managed)") {
		t.Errorf("formatS3Config with nil encryption should report not configured, got: %q", out)
	}
}

func TestFormatS3ConfigWithEncryption(t *testing.T) {
	enc := &aws.BucketEncryption{Algorithm: "AES256"}
	out := formatS3Config("my-bucket", "Enabled", "us-east-1", nil, nil, enc, nil, nil, nil, nil, "1 KiB")
	if !strings.Contains(out, "Server-Side Encryption:") {
		t.Errorf("formatS3Config should include Server-Side Encryption section, got: %q", out)
	}
	if !strings.Contains(out, "Algorithm: AES256") {
		t.Errorf("formatS3Config should display encryption algorithm, got: %q", out)
	}
}

func TestFormatS3ConfigWithKMSEncryption(t *testing.T) {
	enc := &aws.BucketEncryption{Algorithm: "aws:kms", KMSKeyID: "arn:aws:kms:us-east-1:123456789012:key/12345678"}
	out := formatS3Config("my-bucket", "Enabled", "us-east-1", nil, nil, enc, nil, nil, nil, nil, "1 KiB")
	if !strings.Contains(out, "Algorithm: aws:kms") {
		t.Errorf("formatS3Config should display KMS algorithm, got: %q", out)
	}
	if !strings.Contains(out, "KMS Key: arn:aws:kms:us-east-1:123456789012:key/12345678") {
		t.Errorf("formatS3Config should display KMS key ID, got: %q", out)
	}
}
