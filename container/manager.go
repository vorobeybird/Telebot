package container

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

type Manager struct {
	cli *client.Client
}

func NewManager() (*Manager, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}

	// Verify connection immediately
	ctx := context.Background()
	_, err = cli.Ping(ctx)
	if err != nil {
		// Try fallback to rootless socket if default fails
		// Common paths for rootless Docker
		var candidatePaths []string
		if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
			candidatePaths = append(candidatePaths, fmt.Sprintf("unix://%s/docker.sock", xdg))
		}
		// Fallback for typical first user
		candidatePaths = append(candidatePaths, "unix:///run/user/1000/docker.sock")

		for _, path := range candidatePaths {
			// Create a new client pointing to the candidate socket
			cliRootless, errRootless := client.NewClientWithOpts(
				client.FromEnv,
				client.WithHost(path),
				client.WithAPIVersionNegotiation(),
			)
			if errRootless == nil {
				if _, errPing := cliRootless.Ping(ctx); errPing == nil {
					// Success with rootless socket! Replace the client.
					cli.Close() // Close the old failed client
					return &Manager{cli: cliRootless}, nil
				}
				cliRootless.Close()
			}
		}

		host := os.Getenv("DOCKER_HOST")
		if host == "" {
			host = "default (unix:///var/run/docker.sock)"
		}
		// Return the original error, but mention the fallback attempt
		return nil, fmt.Errorf("failed to connect to Docker Daemon. Host: %s. Fallback paths %v also failed. Error: %w", host, candidatePaths, err)
	}

	return &Manager{cli: cli}, nil
}

func (m *Manager) StartJupyter(ctx context.Context) (string, error) {
	imageName := "jupyter/base-notebook:latest"
	containerName := "telebot-jupyter"

	// Check if image exists, pull if not
	_, _, err := m.cli.ImageInspectWithRaw(ctx, imageName)
	if client.IsErrNotFound(err) {
		reader, err := m.cli.ImagePull(ctx, imageName, types.ImagePullOptions{})
		if err != nil {
			return "", fmt.Errorf("failed to pull image: %w", err)
		}
		defer reader.Close()
		io.Copy(os.Stdout, reader) // Stream pull output to stdout (optional)
	} else if err != nil {
		return "", fmt.Errorf("failed to inspect image: %w", err)
	}

	// Check if container already exists
	_, err = m.cli.ContainerInspect(ctx, containerName)
	if err == nil {
		return "", fmt.Errorf("container %s already exists", containerName)
	} else if !client.IsErrNotFound(err) {
		return "", fmt.Errorf("failed to check container existence: %w", err)
	}

	// Configure container
	config := &container.Config{
		Image: imageName,
		ExposedPorts: nat.PortSet{
			"8888/tcp": struct{}{},
		},
	}
	hostConfig := &container.HostConfig{
		PortBindings: nat.PortMap{
			"8888/tcp": []nat.PortBinding{
				{
					HostIP:   "0.0.0.0",
					HostPort: "8888",
				},
			},
		},
	}

	resp, err := m.cli.ContainerCreate(ctx, config, hostConfig, nil, nil, containerName)
	if err != nil {
		return "", fmt.Errorf("failed to create container: %w", err)
	}

	if err := m.cli.ContainerStart(ctx, resp.ID, types.ContainerStartOptions{}); err != nil {
		return "", fmt.Errorf("failed to start container: %w", err)
	}

	return fmt.Sprintf("Jupyter started. Access it at http://localhost:8888 (ID: %s)", resp.ID[:10]), nil
}

func (m *Manager) StopJupyter(ctx context.Context) (string, error) {
	containerName := "telebot-jupyter"

	if err := m.cli.ContainerStop(ctx, containerName, container.StopOptions{}); err != nil {
		// If container not found, considered already stopped/removed or never existed
		if client.IsErrNotFound(err) {
			return "Jupyter container not found.", nil
		}
		return "", fmt.Errorf("failed to stop container: %w", err)
	}

	if err := m.cli.ContainerRemove(ctx, containerName, types.ContainerRemoveOptions{}); err != nil {
		return "", fmt.Errorf("failed to remove container: %w", err)
	}

	return "Jupyter container stopped and removed.", nil
}
