package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v2"
)

// version is set via ldflags during build
var version = "dev"

type Config struct {
	ShortCommands []ShortCommand `yaml:"shortcommands"`
}

type ShortCommand struct {
	Name     string    `yaml:"name"`
	CurrentWorkingDirectory string   `yaml:"cwd"`
	Commands []Command `yaml:"commands"`
}

type Command struct {
	Name                    string   `yaml:"name"`
	Description             string   `yaml:"description"`
	CurrentWorkingDirectory string   `yaml:"cwd"`
	Do                      []DoStep `yaml:"do"`
}

type DoStep struct {
	Command         string
	SkipIfUnchanged []string
}

// UnmarshalYAML allows DoStep to accept both string and object formats
func (d *DoStep) UnmarshalYAML(unmarshal func(interface{}) error) error {
	// Try to unmarshal as a string first
	var str string
	if err := unmarshal(&str); err == nil {
		d.Command = str
		return nil
	}

	// If that fails, unmarshal as an object
	var obj struct {
		Command         string   `yaml:"command"`
		SkipIfUnchanged []string `yaml:"skip-if-unchanged"`
	}
	if err := unmarshal(&obj); err != nil {
		return err
	}
	d.Command = obj.Command
	d.SkipIfUnchanged = obj.SkipIfUnchanged
	return nil
}

type CacheData struct {
	Files   map[string]string `json:"files"`
	LastRun time.Time         `json:"last_run"`
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	if err == nil {
		return true
	}

	if os.IsNotExist(err) {
		return false
	}

	return false
}

var ConsoleColors = map[string]string{
	"Reset":  "\033[0m",
	"Red":    "\033[31m",
	"Yellow": "\033[33m",
}

func getCacheDir() string {
	home, _ := os.UserHomeDir()

	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "shortcommand")
	case "windows":
		if appData := os.Getenv("LOCALAPPDATA"); appData != "" {
			return filepath.Join(appData, "shortcommand", "cache")
		}
		return filepath.Join(home, "AppData", "Local", "shortcommand", "cache")
	default: // linux and others
		if xdgCache := os.Getenv("XDG_CACHE_HOME"); xdgCache != "" {
			return filepath.Join(xdgCache, "shortcommand")
		}
		return filepath.Join(home, ".cache", "shortcommand")
	}
}

func getCacheFilePath(shortCommandName, commandName, cwd string) string {
	// Create a unique identifier based on shortcommand name, command name, and cwd
	identifier := fmt.Sprintf("%s-%s-%s", shortCommandName, commandName, cwd)
	// Replace problematic characters
	identifier = strings.ReplaceAll(identifier, "/", "-")
	identifier = strings.ReplaceAll(identifier, "\\", "-")
	identifier = strings.ReplaceAll(identifier, "~", "")
	identifier = strings.ReplaceAll(identifier, " ", "-")
	identifier = strings.ToLower(identifier)

	cacheDir := getCacheDir()
	return filepath.Join(cacheDir, identifier+".json")
}

func calculateFileHash(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func readCache(cacheFilePath string) (*CacheData, error) {
	data, err := os.ReadFile(cacheFilePath)
	if err != nil {
		return nil, err
	}

	var cache CacheData
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}

	return &cache, nil
}

func writeCache(cacheFilePath string, cache *CacheData) error {
	// Ensure cache directory exists
	cacheDir := filepath.Dir(cacheFilePath)
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(cacheFilePath, data, 0644)
}

func shouldSkipCommand(step DoStep, cwd string, cacheFilePath string) bool {
	if len(step.SkipIfUnchanged) == 0 {
		return false
	}

	// Read existing cache
	cache, err := readCache(cacheFilePath)
	if err != nil {
		// No cache or error reading - need to run
		return false
	}

	// Check all watched files
	for _, relPath := range step.SkipIfUnchanged {
		absPath := filepath.Join(cwd, relPath)

		// Calculate current hash
		currentHash, err := calculateFileHash(absPath)
		if err != nil {
			// File doesn't exist or can't read - need to run
			return false
		}

		// Check if hash changed
		cachedHash, exists := cache.Files[absPath]
		if !exists || cachedHash != currentHash {
			// File is new or changed - need to run
			return false
		}
	}

	// All files unchanged
	return true
}

func updateCache(step DoStep, cwd string, cacheFilePath string) error {
	if len(step.SkipIfUnchanged) == 0 {
		return nil
	}

	cache := &CacheData{
		Files:   make(map[string]string),
		LastRun: time.Now(),
	}

	// Calculate hashes for all watched files
	for _, relPath := range step.SkipIfUnchanged {
		absPath := filepath.Join(cwd, relPath)
		hash, err := calculateFileHash(absPath)
		if err != nil {
			// If we can't hash the file, don't cache it
			continue
		}
		cache.Files[absPath] = hash
	}

	return writeCache(cacheFilePath, cache)
}

func executeCommand(commandToRun string, currentWorkingDirectory string) error {
	cmd := exec.Command("sh", "-c", commandToRun)
	if currentWorkingDirectory != "" {
		currentWorkingDirectoryResolved := os.ExpandEnv(currentWorkingDirectory)
		if strings.HasPrefix(currentWorkingDirectoryResolved, "~") {
			home, _ := os.UserHomeDir()
			currentWorkingDirectoryResolved = home + currentWorkingDirectoryResolved[1:]
		}
		if !fileExists(currentWorkingDirectoryResolved) {
			fmt.Printf("%sUnable to find given working directory: %s%s\n", ConsoleColors["Red"], currentWorkingDirectory, ConsoleColors["Reset"])
		}
		cmd.Dir = currentWorkingDirectoryResolved
	}

	stdout := io.Writer(os.Stdout)
	stderr := io.Writer(os.Stderr)

	cmd.Stderr = stderr
	cmd.Stdout = stdout

	cmd.Start()

	return cmd.Wait()
}

func run(args []string, forceFlag, clearCacheFlag bool) int {
	// Handle --clear-cache
	if clearCacheFlag {
		cacheDir := getCacheDir()
		if err := os.RemoveAll(cacheDir); err != nil {
			fmt.Printf("%sError clearing cache: %v%s\n", ConsoleColors["Red"], err, ConsoleColors["Reset"])
			return 1
		}
		fmt.Printf("Cache cleared: %s\n", cacheDir)
		return 0
	}

	shortcommandPath := os.Getenv("SHORTCOMMAND_CONFIG")

	if shortcommandPath == "" {
		fmt.Println("SHORTCOMMAND_CONFIG env not found or empty")
		return 1
	}

	yamlFile, err := os.ReadFile(shortcommandPath)

	if err != nil {
		fmt.Println("Unable to find file specified in SHORTCOMMAND_CONFIG: ", shortcommandPath)
		return 1
	}

	var parsedConfig Config

	err = yaml.Unmarshal(yamlFile, &parsedConfig)
	if err != nil {
		fmt.Println("Invalid config file given")
		return 1
	}

	if len(args) < 1 {
		fmt.Println("Available commands")
		for _, shortCommand := range parsedConfig.ShortCommands {
			fmt.Printf("%s\n", shortCommand.Name)
			for _, command := range shortCommand.Commands {
				fmt.Printf("%s%s%s%s\n", "  ", command.Name, "\t", command.Description)
			}
		}
		return 0
	}

	if len(args) < 2 {
		for _, shortCommand := range parsedConfig.ShortCommands {
			if shortCommand.Name == args[0] {
				fmt.Printf("Available sub commands for %s\n", args[0])
				for _, command := range shortCommand.Commands {
					fmt.Printf("%s%s%s\n", command.Name, "\t", command.Description)
				}
				break
			}
		}
		return 0
	}

       for _, shortCommand := range parsedConfig.ShortCommands {
	       if shortCommand.Name == args[0] {
		       for _, command := range shortCommand.Commands {
			       if command.Name == args[1] {
				       fmt.Println(shortCommand.Name, ">", command.Name, ":", command.Description)

				       // Determine working directory: command > shortcommand > process cwd
				       cwd := command.CurrentWorkingDirectory
				       if cwd == "" {
					       cwd = shortCommand.CurrentWorkingDirectory
				       }
				       if cwd == "" {
					       cwd, _ = os.Getwd()
				       } else {
					       cwd = os.ExpandEnv(cwd)
					       if strings.HasPrefix(cwd, "~") {
						       home, _ := os.UserHomeDir()
						       cwd = home + cwd[1:]
					       }
				       }

				       cacheFilePath := getCacheFilePath(shortCommand.Name, command.Name, cwd)

				       for i, step := range command.Do {
					       // Check if we should skip this command
					       if !forceFlag && shouldSkipCommand(step, cwd, cacheFilePath) {
						       fmt.Printf("%s⏭️  Skipping: %s (no changes detected)%s\n",
							       ConsoleColors["Yellow"], step.Command, ConsoleColors["Reset"])
						       continue
					       }

					       fmt.Println(">", step.Command)
					       err = executeCommand(step.Command, cwd)

					       if err != nil {
						       if i < len(command.Do)-1 {
							       fmt.Printf("%sNot continuing with the next command in do sequence as previous command errored out%s\n", ConsoleColors["Red"], ConsoleColors["Reset"])
							       return 1
						       }
					       } else {
						       // Update cache if command succeeded and has skip-if-unchanged
						       if err := updateCache(step, cwd, cacheFilePath); err != nil {
							       // Just log the error, don't fail the command
							       fmt.Printf("%sWarning: Failed to update cache: %v%s\n",
								       ConsoleColors["Yellow"], err, ConsoleColors["Reset"])
						       }
					       }
				       }
				       fmt.Println()
				       return 0
			       }
		       }
		       break
	       }
       }

	fmt.Println("No matching command found for given arguments")
	return 1
}

func main() {
	// Parse command-line flags
	versionFlag := flag.Bool("version", false, "Print version information")
	forceFlag := flag.Bool("force", false, "Force execution, ignoring cache")
	clearCacheFlag := flag.Bool("clear-cache", false, "Clear all cache files")
	flag.Parse()

	// Handle version flag
	if *versionFlag {
		fmt.Printf("shortcommand version %s\n", version)
		os.Exit(0)
	}

	os.Exit(run(flag.Args(), *forceFlag, *clearCacheFlag))
}
