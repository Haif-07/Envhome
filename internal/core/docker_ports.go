package core

import (
	"context"
	"os"
)

type PublishedPort struct {
	ContainerID, Container, HostIP, Protocol string
	HostPort, ContainerPort                  int
}

// PublishedPorts reads one lightweight Engine endpoint, without resource stats.
func (d *DockerClient) PublishedPorts(ctx context.Context) ([]PublishedPort, error) {
	if d.Client == nil {
		info, err := os.Stat(d.socket())
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			return nil, nil
		}
	}
	var containers []struct {
		ID    string `json:"Id"`
		Names []string
		Ports []struct {
			IP, Type                string
			PrivatePort, PublicPort int
		}
	}
	if err := d.request(ctx, "GET", "/containers/json?all=0", &containers); err != nil {
		return nil, err
	}
	var out []PublishedPort
	for _, c := range containers[:min(100, len(containers))] {
		name := c.ID[:min(12, len(c.ID))]
		if len(c.Names) > 0 {
			name = c.Names[0]
			if len(name) > 0 && name[0] == '/' {
				name = name[1:]
			}
		}
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				out = append(out, PublishedPort{ContainerID: c.ID, Container: name, HostIP: p.IP, Protocol: p.Type, HostPort: p.PublicPort, ContainerPort: p.PrivatePort})
			}
		}
	}
	return out, nil
}
