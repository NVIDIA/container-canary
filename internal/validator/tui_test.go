/*
* SPDX-FileCopyrightText: Copyright (c) <2026> NVIDIA CORPORATION & AFFILIATES. All rights reserved.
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

package validator

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	canaryv1 "github.com/nvidia/container-canary/internal/apis/v1"
	"github.com/nvidia/container-canary/internal/container"
	"github.com/stretchr/testify/require"
)

type resultContainer struct {
	container.ContainerInterface
}

func (resultContainer) Remove() error { return nil }

// Start at the result queue so the order of completion is deterministic.
type resultModel struct{ model }

func (m resultModel) Init() tea.Cmd { return waitForChecks(m.sub) }

func TestCheckOutput(t *testing.T) {
	for _, tc := range []struct {
		name     string
		results  []checkResult
		tty      bool
		statuses []string
		passed   bool
		summary  string
	}{
		{
			name:     "single check",
			results:  []checkResult{{Index: 0, Passed: true}},
			statuses: []string{"passed"},
			passed:   true,
			summary:  "validation passed",
		},
		{
			name:     "last check finishes first",
			results:  []checkResult{{Index: 1, Passed: false}, {Index: 0, Passed: true}},
			tty:      true,
			statuses: []string{"passed", "failed"},
			passed:   false,
			summary:  "validation failed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := []canaryv1.Check{{Description: "first check"}, {Description: "second check"}}
			m, _ := handleContainerStarted(model{
				sub:             make(chan checkResult, len(tc.results)),
				validator:       &canaryv1.Validator{Checks: checks[:len(tc.results)]},
				progress:        progress.New(),
				allChecksPassed: true,
				tty:             tc.tty,
			}, containerStarted{Container: resultContainer{}})
			for _, result := range tc.results {
				m.sub <- result
			}

			var output bytes.Buffer
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			program := tea.NewProgram(resultModel{m}, tea.WithInput(nil), tea.WithOutput(&output), tea.WithContext(ctx))
			final, err := program.Run()
			require.NoError(t, err)
			got := output.String()
			last := -1
			for i, check := range m.validator.Checks {
				require.Equal(t, 1, strings.Count(got, check.Description), got)
				pos := strings.Index(got, check.Description)
				require.Greater(t, pos, last, got)
				line, _, _ := strings.Cut(got[pos:], "\n")
				require.Contains(t, line, tc.statuses[i])
				last = pos
			}
			require.Equal(t, 1, strings.Count(got, tc.summary), got)
			require.Greater(t, strings.Index(got, tc.summary), last, got)
			require.Equal(t, tc.passed, final.(model).Passed())
			require.Equal(t, 1.0, final.(model).progress.Percent())
			if tc.tty {
				require.Contains(t, got, "100%")
			} else {
				require.NotContains(t, got, "100%")
			}
		})
	}
}
