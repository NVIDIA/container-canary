/*
* SPDX-FileCopyrightText: Copyright (c) <2022> NVIDIA CORPORATION & AFFILIATES. All rights reserved.
* SPDX-License-Identifier: Apache-2.0
*
* Licensed under the Apache License, Version 2.0 (the "License");
* you may not use this file except in compliance with the License.
* You may obtain a copy of the License at
*
* http://www.apache.org/licenses/LICENSE-2.0
*
* Unless required by applicable law or agreed to in writing, software
* distributed under the License is distributed on an "AS IS" BASIS,
* WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
* See the License for the specific language governing permissions and
* limitations under the License.
 */

package container

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	canaryv1 "github.com/nvidia/container-canary/internal/apis/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
)

func TestCheckForDocker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test Docker CLI uses a POSIX shell")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	assert.EqualError(t, CheckForDocker(), "Docker is missing")

	const docker = `#!/bin/sh
[ "$*" = "ps" ] || exit 2
echo "container list"
echo "$TEST_DOCKER_STDERR" >&2
exit "$TEST_DOCKER_EXIT"
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0755))
	t.Setenv("TEST_DOCKER_EXIT", "0")
	t.Setenv("TEST_DOCKER_STDERR", "warning")
	assert.NoError(t, CheckForDocker())

	t.Setenv("TEST_DOCKER_EXIT", "1")
	for _, tc := range []struct{ stderr, want string }{
		{"cannot connect to the Docker daemon", "docker ps failed: exit status 1: cannot connect to the Docker daemon"},
		{"permission denied", "docker ps failed: exit status 1: permission denied"},
		{"", "docker ps failed: exit status 1"},
	} {
		t.Setenv("TEST_DOCKER_STDERR", tc.stderr)
		err := CheckForDocker()
		assert.EqualError(t, err, tc.want)
		var exitErr *exec.ExitError
		assert.ErrorAs(t, err, &exitErr)
	}
}

func TestDockerContainer(t *testing.T) {
	assert := assert.New(t)
	env := []v1.EnvVar{
		{Name: "FOO", Value: "BAR"},
	}
	ports := []v1.ServicePort{
		{Port: 80, Protocol: "TCP"},
	}
	volumes := []canaryv1.Volume{
		{MountPath: "/foo"},
	}
	c := New("nginx", env, ports, volumes, nil, nil)

	err := c.Start(10)

	defer func() {
		err := c.Remove()
		assert.Nil(err)
	}()

	if err != nil {
		t.Errorf("Failed to start container: %s", err.Error())
		return
	}

	status, err := c.Status()
	if err != nil {
		t.Errorf("Failed to inspect container: %s", err.Error())
		return
	}
	assert.Contains(status.RunCommand, "docker run", "Run command not stored correctly")

	uname, err := c.Exec("uname", "-a")
	if err != nil {
		t.Errorf("Failed to exec command in container: %s", err.Error())
		return
	}
	if !strings.Contains(uname, "Linux") {
		t.Error("Output for command 'uname' did not contain expected string 'Linux'")
		return
	}
}
func TestDockerContainerRemoves(t *testing.T) {
	c := New("nginx", nil, nil, nil, nil, nil)

	err := c.Start(10)
	if err != nil {
		t.Errorf("Failed to start container: %s", err.Error())
		return
	}

	err = c.Remove()
	if err != nil {
		t.Errorf("Failed to remove container: %s", err.Error())
		return
	}
}
