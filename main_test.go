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

func TestShortCommandLevelCwd(t *testing.T) {
	// Test that commands inherit the shortcommand-level cwd
	tmpDir := t.TempDir()
	testConfigPath := filepath.Join(tmpDir, "test-config.yml")
	shortCommandDir := filepath.Join(tmpDir, "shortcommand-dir")
	commandDir := filepath.Join(tmpDir, "command-dir")

	// Create test directories
	if err := os.MkdirAll(shortCommandDir, 0755); err != nil {
		t.Fatalf("Failed to create shortcommand directory: %v", err)
	}
	if err := os.MkdirAll(commandDir, 0755); err != nil {
		t.Fatalf("Failed to create command directory: %v", err)
	}

	t.Run("InheritsShortCommandCwd", func(t *testing.T) {
		// Create config with shortcommand-level cwd
		configContent := `shortcommands:
  - name: TestCwd
    cwd: ` + shortCommandDir + `
    commands:
      - name: test
        description: Test shortcommand-level cwd
        do:
          - pwd > output.txt
`

		if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to create test config: %v", err)
		}

		// Set environment variable for config
		oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
		os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
		defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

		// Run command
		exitCode := run([]string{"TestCwd", "test"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check that command ran in shortCommandDir
		outputFile := filepath.Join(shortCommandDir, "output.txt")
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		pwd := strings.TrimSpace(string(content))
		if pwd != shortCommandDir {
			t.Errorf("Expected command to run in %s, but ran in %s", shortCommandDir, pwd)
		}
	})

	t.Run("CommandCwdOverridesShortCommandCwd", func(t *testing.T) {
		// Create config with both shortcommand-level and command-level cwd
		configContent := `shortcommands:
  - name: TestCwd
    cwd: ` + shortCommandDir + `
    commands:
      - name: test
        description: Test command-level cwd override
        cwd: ` + commandDir + `
        do:
          - pwd > output.txt
`

		if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to create test config: %v", err)
		}

		// Set environment variable for config
		oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
		os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
		defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

		// Run command
		exitCode := run([]string{"TestCwd", "test"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check that command ran in commandDir (command-level cwd takes precedence)
		outputFile := filepath.Join(commandDir, "output.txt")
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		pwd := strings.TrimSpace(string(content))
		if pwd != commandDir {
			t.Errorf("Expected command to run in %s (command-level cwd), but ran in %s", commandDir, pwd)
		}
	})

	t.Run("MultipleCommandsShareShortCommandCwd", func(t *testing.T) {
		// Create config with multiple commands sharing shortcommand-level cwd
		configContent := `shortcommands:
  - name: TestCwd
    cwd: ` + shortCommandDir + `
    commands:
      - name: test1
        description: Test command 1
        do:
          - echo "test1" > output1.txt
      - name: test2
        description: Test command 2
        do:
          - echo "test2" > output2.txt
`

		if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to create test config: %v", err)
		}

		// Set environment variable for config
		oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
		os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
		defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

		// Run first command
		exitCode := run([]string{"TestCwd", "test1"}, false, false)
		if exitCode != 0 {
			t.Fatalf("Expected exit code 0 for test1, got %d", exitCode)
		}

		// Run second command
		exitCode = run([]string{"TestCwd", "test2"}, false, false)
		if exitCode != 0 {
			t.Fatalf("Expected exit code 0 for test2, got %d", exitCode)
		}

		// Check that both commands created files in shortCommandDir
		output1File := filepath.Join(shortCommandDir, "output1.txt")
		output2File := filepath.Join(shortCommandDir, "output2.txt")

		if _, err := os.Stat(output1File); os.IsNotExist(err) {
			t.Errorf("Expected output1.txt to exist in %s", shortCommandDir)
		}

		if _, err := os.Stat(output2File); os.IsNotExist(err) {
			t.Errorf("Expected output2.txt to exist in %s", shortCommandDir)
		}
	})

	t.Run("ShortCommandCwdWithTilde", func(t *testing.T) {
		// Create config with tilde in shortcommand-level cwd
		configContent := `shortcommands:
  - name: TestCwd
    cwd: "~"
    commands:
      - name: test
        description: Test tilde expansion in shortcommand-level cwd
        do:
          - pwd > test-shortcommand-cwd.txt
`

		if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to create test config: %v", err)
		}

		// Set environment variable for config
		oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
		os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
		defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

		// Run command
		exitCode := run([]string{"TestCwd", "test"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check that command ran in home directory
		homeDir, _ := os.UserHomeDir()
		outputFile := filepath.Join(homeDir, "test-shortcommand-cwd.txt")
		defer os.Remove(outputFile) // Clean up

		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		pwd := strings.TrimSpace(string(content))
		if pwd != homeDir {
			t.Errorf("Expected command to run in home directory %s, but ran in %s", homeDir, pwd)
		}
	})

	t.Run("ShortCommandCwdWithEnvVar", func(t *testing.T) {
		// Set a test environment variable
		testEnvDir := filepath.Join(tmpDir, "env-dir")
		if err := os.MkdirAll(testEnvDir, 0755); err != nil {
			t.Fatalf("Failed to create env directory: %v", err)
		}
		os.Setenv("TEST_CWD_DIR", testEnvDir)
		defer os.Unsetenv("TEST_CWD_DIR")

		// Create config with environment variable in shortcommand-level cwd
		configContent := `shortcommands:
  - name: TestCwd
    cwd: "$TEST_CWD_DIR"
    commands:
      - name: test
        description: Test env var expansion in shortcommand-level cwd
        do:
          - pwd > output.txt
`

		if err := os.WriteFile(testConfigPath, []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to create test config: %v", err)
		}

		// Set environment variable for config
		oldConfig := os.Getenv("SHORTCOMMAND_CONFIG")
		os.Setenv("SHORTCOMMAND_CONFIG", testConfigPath)
		defer os.Setenv("SHORTCOMMAND_CONFIG", oldConfig)

		// Run command
		exitCode := run([]string{"TestCwd", "test"}, false, false)

		if exitCode != 0 {
			t.Fatalf("Expected exit code 0, got %d", exitCode)
		}

		// Check that command ran in env directory
		outputFile := filepath.Join(testEnvDir, "output.txt")
		content, err := os.ReadFile(outputFile)
		if err != nil {
			t.Fatalf("Failed to read output file: %v", err)
		}

		pwd := strings.TrimSpace(string(content))
		if pwd != testEnvDir {
			t.Errorf("Expected command to run in env directory %s, but ran in %s", testEnvDir, pwd)
		}
	})
}
