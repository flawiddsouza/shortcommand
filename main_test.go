package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConditionalCommandExecution(t *testing.T) {
	// Setup: Create a temporary directory for testing
	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "test-config.yml")
	testProjectDir := filepath.Join(tmpDir, "test-project")

	// Create test project directory
	if err := os.MkdirAll(testProjectDir, 0755); err != nil {
		t.Fatalf("Failed to create test project directory: %v", err)
	}

	// Create test package files
	packageJSON := filepath.Join(testProjectDir, "package.json")
	packageLock := filepath.Join(testProjectDir, "package-lock.json")
	outputFile := filepath.Join(testProjectDir, "output.txt")

	if err := os.WriteFile(packageJSON, []byte(`{"name":"test","version":"1.0.0"}`), 0644); err != nil {
		t.Fatalf("Failed to create package.json: %v", err)
	}

	if err := os.WriteFile(packageLock, []byte(`{"lockfileVersion":2}`), 0644); err != nil {
		t.Fatalf("Failed to create package-lock.json: %v", err)
	}

	// Create test config
	configContent := `shortcommands:
  - name: TestProject
    commands:
      - name: install
        description: Test conditional command execution
        cwd: ` + testProjectDir + `
        do:
          - echo "step1" > output.txt
          - command: echo "step2-cached" >> output.txt
            skip-if-unchanged:
              - package.json
              - package-lock.json
          - echo "step3" >> output.txt
`

	if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create test config: %v", err)
	}

	// Set environment variable for config
	oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
	os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
	defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

	// Test 1: First run - should execute all commands
	t.Run("FirstRun_ExecutesAllCommands", func(t *testing.T) {
		// Clean output file
		os.Remove(outputFile)

		exitCode := run([]string{"TestProject", "install"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check output file content
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		if len(lines) != 3 {
			t.Errorf("Expected 3 lines in output, got %d: %v", len(lines), lines)
		}

		if !strings.Contains(string(content), "step2-cached") {
			t.Errorf("Expected step2-cached in output file, got: %s", content)
		}
	})

	// Test 2: Second run without changes - should skip cached command
	t.Run("SecondRun_SkipsCachedCommand", func(t *testing.T) {
		// Clean output file
		os.Remove(outputFile)

		// Wait a moment to ensure cache is written
		time.Sleep(100 * time.Millisecond)

		exitCode := run([]string{"TestProject", "install"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check output file - should only have step1 and step3
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		if len(lines) != 2 {
			t.Errorf("Expected 2 lines in output (step2 skipped), got %d: %v", len(lines), lines)
		}

		if strings.Contains(string(content), "step2-cached") {
			t.Errorf("Step2 should have been skipped, but found it in output: %s", content)
		}
	})

	// Test 3: Modify file - should execute cached command again
	t.Run("ModifiedFile_ExecutesCachedCommand", func(t *testing.T) {
		// Modify package.json
		if err := os.WriteFile(packageJSON, []byte(`{"name":"test","version":"2.0.0"}`), 0644); err != nil {
			t.Fatalf("Failed to modify package.json: %v", err)
		}

		// Clean output file
		os.Remove(outputFile)

		// Wait a moment
		time.Sleep(100 * time.Millisecond)

		exitCode := run([]string{"TestProject", "install"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check output file - should have all 3 steps again
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		if len(lines) != 3 {
			t.Errorf("Expected 3 lines in output, got %d: %v", len(lines), lines)
		}

		if !strings.Contains(string(content), "step2-cached") {
			t.Errorf("Expected step2-cached in output file, got: %s", content)
		}
	})

	// Test 3b: Modify only package-lock.json - should also execute cached command
	t.Run("ModifiedPackageLock_ExecutesCachedCommand", func(t *testing.T) {
		// Modify package-lock.json (not package.json)
		if err := os.WriteFile(packageLock, []byte(`{"lockfileVersion":3}`), 0644); err != nil {
			t.Fatalf("Failed to modify package-lock.json: %v", err)
		}

		// Clean output file
		os.Remove(outputFile)

		// Wait a moment
		time.Sleep(100 * time.Millisecond)

		exitCode := run([]string{"TestProject", "install"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check output file - should have all 3 steps again
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		if len(lines) != 3 {
			t.Errorf("Expected 3 lines in output, got %d: %v", len(lines), lines)
		}

		if !strings.Contains(string(content), "step2-cached") {
			t.Errorf("Expected step2-cached in output file after package-lock.json change, got: %s", content)
		}
	})

	// Test 4: Force flag - should execute even with no changes
	t.Run("ForceFlag_ExecutesCachedCommand", func(t *testing.T) {
		// Clean output file
		os.Remove(outputFile)

		// Wait a moment
		time.Sleep(100 * time.Millisecond)

		exitCode := run([]string{"TestProject", "install"}, true, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check output file - should have all 3 steps
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		if len(lines) != 3 {
			t.Errorf("Expected 3 lines in output with --force, got %d: %v", len(lines), lines)
		}
	})

	// Test 5: Clear cache flag
	t.Run("ClearCacheFlag_RemovesCacheFiles", func(t *testing.T) {
		exitCode := run([]string{}, false, true)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0 for clear cache, got %d", exitCode)
		}

		// After clearing cache, next run should execute the cached command
		os.Remove(outputFile)
		time.Sleep(100 * time.Millisecond)

		exitCode = run([]string{"TestProject", "install"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Command after cache clear failed with exit code %d", exitCode)
		}

		// Check that all steps executed (cache was cleared)
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		if !strings.Contains(string(content), "step2-cached") {
			t.Errorf("Expected step2 to execute after cache clear, got: %s", content)
		}
	})
}

func TestBackwardCompatibility(t *testing.T) {
	// Test that old-style string commands still work
	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "test-config.yml")
	outputFile := filepath.Join(tmpDir, "output.txt")

	// Create config with only string commands (old style)
	configContent := `shortcommands:
  - name: OldStyle
    commands:
      - name: test
        description: Test backward compatibility
        cwd: ` + tmpDir + `
        do:
          - echo "command1" > output.txt
          - echo "command2" >> output.txt
          - echo "command3" >> output.txt
`

	if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create test config: %v", err)
	}

	// Set environment variable for config
	oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
	os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
	defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

	// Run command
	exitCode := run([]string{"OldStyle", "test"}, false, false)

	if exitCode != 0 {
		t.Fatalf("Expected exit code 0, got %d", exitCode)
	}

	// Check that all commands executed
	content, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 3 {
		t.Errorf("Expected 3 lines in output, got %d: %v", len(lines), lines)
	}

	expected := []string{"command1", "command2", "command3"}
	for i, line := range lines {
		if !strings.Contains(line, expected[i]) {
			t.Errorf("Line %d: expected %s, got %s", i+1, expected[i], line)
		}
	}
}
