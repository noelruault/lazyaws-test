package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/noelruault/lazyaws/apps/aws"
)

func TestFormatECSClusterConfig(t *testing.T) {
	c := &aws.ECSCluster{Name: "prod", Status: "ACTIVE", RunningTasksCount: 2, ConsoleURL: "https://example/console"}
	data := &aws.ECSClusterData{
		Services: []aws.ECSService{
			{Name: "web", Status: "ACTIVE", DesiredCount: 2, RunningCount: 2},
		},
	}

	out := formatECSClusterConfig(c, data)

	for _, want := range []string{"prod", "https://example/console", "web"} {
		if !strings.Contains(out, want) {
			t.Errorf("formatECSClusterConfig() missing %q in:\n%s", want, out)
		}
	}
}

func TestFormatECSClusterConfigNoServices(t *testing.T) {
	c := &aws.ECSCluster{Name: "empty"}
	data := &aws.ECSClusterData{}

	out := formatECSClusterConfig(c, data)

	if !strings.Contains(out, "none") {
		t.Errorf("formatECSClusterConfig() with no services should mention \"none\", got:\n%s", out)
	}
}

func TestFormatECSTaskConfig(t *testing.T) {
	task := &aws.ECSTask{
		ID: "abc123", Status: "RUNNING", ConsoleURL: "https://example/task",
		Config: aws.ECSTaskConfig{LaunchType: "FARGATE", TaskDefinition: "web:3"},
		Containers: []aws.ECSContainer{
			{Name: "web", LastStatus: "RUNNING", ImageURI: "nginx:latest",
				Ports: []aws.ECSPortMapping{{ContainerPort: 80, HostPort: 8080, Protocol: "tcp"}}},
		},
		Attachments: []aws.ECSAttachment{{Type: "ElasticNetworkInterface", Details: map[string]string{"subnetId": "subnet-1"}}},
	}

	out := formatECSTaskConfig(task)

	for _, want := range []string{"abc123", "FARGATE", "web:3", "nginx:latest", "host:8080", "container:80/tcp", "ElasticNetworkInterface"} {
		if !strings.Contains(out, want) {
			t.Errorf("formatECSTaskConfig() missing %q in:\n%s", want, out)
		}
	}
}

func TestFormatECSLogStreams(t *testing.T) {
	base := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	streams := []aws.ECSLogStream{
		{Container: "web", Events: []aws.ECSLogEvent{
			{Timestamp: base.Add(2 * time.Second), Message: "second"},
			{Timestamp: base, Message: "first"},
		}},
	}

	out := formatECSLogStreams(streams)

	firstIdx := strings.Index(out, "first")
	secondIdx := strings.Index(out, "second")
	if firstIdx == -1 || secondIdx == -1 || firstIdx > secondIdx {
		t.Errorf("formatECSLogStreams() did not sort events chronologically:\n%s", out)
	}
	if !strings.Contains(out, "web") {
		t.Errorf("formatECSLogStreams() missing container name in:\n%s", out)
	}
}

func TestFormatECSLogStreamsNone(t *testing.T) {
	if got := formatECSLogStreams(nil); !strings.Contains(got, "no logs configured") {
		t.Errorf("formatECSLogStreams(nil) = %q, want a \"no logs configured\" message", got)
	}
}
