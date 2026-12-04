package main

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	runtimeapi "k8s.io/cri-api/pkg/apis/runtime/v1"
)

// Labels set on every pod and container kailet creates. They are used to find
// kailet's own objects and to avoid touching others in the same runtime
// (for example Kubernetes pods, which also live in containerd's k8s.io namespace).
const (
	labelManaged = "app.kai/managed"
	labelPod     = "app.kai/pod"
)

type criClient struct {
	conn *grpc.ClientConn
	rt   runtimeapi.RuntimeServiceClient
	img  runtimeapi.ImageServiceClient
}

func dial(endpoint string) (*criClient, error) {
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("kết nối %s: %w", endpoint, err)
	}
	return &criClient{
		conn: conn,
		rt:   runtimeapi.NewRuntimeServiceClient(conn),
		img:  runtimeapi.NewImageServiceClient(conn),
	}, nil
}

func (c *criClient) Close() error { return c.conn.Close() }

// findPod returns the sandbox of the named pod, or nil if it does not exist.
func (c *criClient) findPod(ctx context.Context, name string) (*runtimeapi.PodSandbox, error) {
	resp, err := c.rt.ListPodSandbox(ctx, &runtimeapi.ListPodSandboxRequest{
		Filter: &runtimeapi.PodSandboxFilter{
			LabelSelector: map[string]string{labelManaged: "true", labelPod: name},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Items) == 0 {
		return nil, nil
	}
	return resp.Items[0], nil
}

func (c *criClient) containersOf(ctx context.Context, sandboxID string) ([]*runtimeapi.Container, error) {
	resp, err := c.rt.ListContainers(ctx, &runtimeapi.ListContainersRequest{
		Filter: &runtimeapi.ContainerFilter{PodSandboxId: sandboxID},
	})
	if err != nil {
		return nil, err
	}
	return resp.Containers, nil
}
