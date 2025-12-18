package main

import (
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"time"

	"ldap-generator/ldap"

	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// Config represents the YAML configuration file
type Config struct {
	GroupDistribution []DistributionTier `yaml:"group_distribution"`
}

// DistributionTier represents a single tier in the group distribution
type DistributionTier struct {
	Percentage  float64 `yaml:"percentage"`   // Percentage of total groups (0.05 = 5%)
	UserPercent int     `yaml:"user_percent"` // % of users in these groups
}

func main() {
	// Parse command line arguments
	numUsers := flag.Int("users", 100, "Number of users to generate")
	numAttributes := flag.Int("attributes", 5, "Number of custom attributes per user")
	numGroups := flag.Int("groups", 0, "Number of groups to generate (0 = no groups)")
	configFile := flag.String("config", "ldap-generator/config.yaml", "Path to config file")
	linkGroups := flag.Bool("link-groups", false, "Link LDAP groups to Mattermost (requires admin token)")
	mattermostURL := flag.String("mattermost-url", "http://localhost:8065", "Mattermost server URL")
	mattermostToken := flag.String("mattermost-token", "", "Mattermost admin token for linking groups")
	syncExistingGroups := flag.Bool("sync-existing-groups", false, "Sync membership for existing groups (default: skip)")
	generateUsersFile := flag.Bool("users-file", false, "Generate users.txt file for mattermost-load-test-ng")
	usersFilePath := flag.String("users-file-path", "users.txt", "Output path for users file")
	ldapURL := flag.String("url", "ldap://localhost:10389", "LDAP server URL")
	baseDN := flag.String("basedn", "dc=planetexpress,dc=com", "Base DN")
	bindDN := flag.String("binddn", "cn=admin,dc=planetexpress,dc=com", "Bind DN")
	bindPassword := flag.String("password", "GoodNewsEveryone", "Bind password")
	schemaBindDN := flag.String("schema-binddn", "cn=admin,cn=config", "Schema admin bind DN")
	schemaPassword := flag.String("schema-password", "GoodNewsEveryone", "Schema admin password")

	flag.Parse()

	// Seed random number generator for group distribution
	rand.Seed(time.Now().UnixNano())

	// Setup logging
	log := logrus.New()
	log.SetLevel(logrus.InfoLevel)
	log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
	ldap.SetLogger(log)

	// Configure LDAP connection
	config := &ldap.LDAPConfig{
		URL:            *ldapURL,
		BindDN:         *bindDN,
		BindPassword:   *bindPassword,
		BaseDN:         *baseDN,
		SchemaBindDN:   *schemaBindDN,
		SchemaPassword: *schemaPassword,
	}

	// Create LDAP client
	client := ldap.NewClient(config)

	log.Info("🚀 LDAP User Generator")
	log.Infof("   Users: %d", *numUsers)
	log.Infof("   Attributes: %d", *numAttributes)
	log.Infof("   LDAP URL: %s", *ldapURL)
	log.Infof("   Base DN: %s", *baseDN)

	// Generate users
	users := make([]ldap.LDAPUser, *numUsers)
	for i := 1; i <= *numUsers; i++ {
		username := fmt.Sprintf("user-%d", i)
		users[i-1] = ldap.LDAPUser{
			Username:         username,
			Email:            fmt.Sprintf("%s@example.com", username),
			FirstName:        "User",
			LastName:         fmt.Sprintf("%d", i),
			Password:         "password123",
			Position:         "",
			CustomAttributes: make(map[string]string),
		}

		// Add custom attributes
		for j := 1; j <= *numAttributes; j++ {
			attrName := fmt.Sprintf("attribute-%d", j)
			attrValue := fmt.Sprintf("%s-attribute-%d", username, j)
			users[i-1].CustomAttributes[attrName] = attrValue
		}
	}

	// Generate attribute field definitions
	attributeFields := make([]ldap.UserAttributeField, *numAttributes)
	for i := 1; i <= *numAttributes; i++ {
		attributeFields[i-1] = ldap.UserAttributeField{
			Name:          fmt.Sprintf("attribute-%d", i),
			DisplayName:   fmt.Sprintf("Custom Attribute %d", i),
			Type:          "text",
			LDAPAttribute: fmt.Sprintf("attribute-%d", i),
		}
	}

	// Create database indexes for performance (before importing users)
	if err := client.CreateIndexes(config); err != nil {
		log.Warnf("⚠️  Failed to create indexes (non-fatal): %v", err)
	}

	// Import users to LDAP
	err := client.ImportUsersToLDAP(users, attributeFields, config)
	if err != nil {
		log.Errorf("❌ Failed to import users: %v", err)
		os.Exit(1)
	}

	log.Info("✅ Successfully generated users!")
	log.Infof("   Total users: %d", *numUsers)
	log.Infof("   Attributes per user: %d", *numAttributes)

	// Generate groups if requested
	if *numGroups > 0 {
		log.Info("👥 Generating groups...")
		log.Infof("   Number of groups: %d", *numGroups)

		// Load distribution config
		distConfig, err := loadConfig(*configFile)
		if err != nil {
			log.Warnf("⚠️  Failed to load config file, using defaults: %v", err)
			distConfig = getDefaultConfig()
		}

		err = generateGroups(client, config, *numGroups, *numUsers, distConfig.GroupDistribution, *syncExistingGroups, log)
		if err != nil {
			log.Errorf("❌ Failed to generate groups: %v", err)
			os.Exit(1)
		}

		log.Info("✅ Successfully generated groups!")
		log.Infof("   Total groups: %d", *numGroups)
	}

	// Link groups if requested
	if *linkGroups && *numGroups > 0 {
		if *mattermostToken == "" {
			log.Error("❌ --link-groups requires --mattermost-token")
			os.Exit(1)
		}
		log.Info("🔗 Linking LDAP groups to Mattermost...")
		err = linkAllGroups(*mattermostURL, *mattermostToken, *numGroups, log)
		if err != nil {
			log.Errorf("❌ Failed to link groups: %v", err)
			os.Exit(1)
		}
		log.Info("✅ Successfully linked all groups!")
	}

	// Generate users file for load-test-ng if requested
	if *generateUsersFile {
		log.Info("📝 Generating users file for mattermost-load-test-ng...")
		err = generateLoadTestUsersFile(*usersFilePath, *numUsers, log)
		if err != nil {
			log.Errorf("❌ Failed to generate users file: %v", err)
			os.Exit(1)
		}
		log.Infof("✅ Users file created: %s", *usersFilePath)
		log.Info("   Use this file with: ltag agent -n <users> (set UsersFilePath in config)")
	}
}

// generateLoadTestUsersFile creates a users.txt file for mattermost-load-test-ng
func generateLoadTestUsersFile(filePath string, numUsers int, log *logrus.Logger) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	for i := 1; i <= numUsers; i++ {
		email := fmt.Sprintf("user-%d@example.com", i)
		password := "password123"
		fmt.Fprintf(file, "%s %s\n", email, password)
	}

	log.Infof("   Generated credentials for %d users", numUsers)
	return nil
}

// linkAllGroups links LDAP groups to Mattermost
func linkAllGroups(mattermostURL, token string, numGroups int, log *logrus.Logger) error {
	successCount := 0
	errorCount := 0

	for i := 1; i <= numGroups; i++ {
		groupName := fmt.Sprintf("group-%d", i)

		if err := linkGroup(mattermostURL, token, groupName); err != nil {
			log.Debugf("Failed to link group %s: %v", groupName, err)
			errorCount++
		} else {
			successCount++
		}

		// Progress logging
		if i%10 == 0 || i == numGroups {
			log.Infof("   Linked %d/%d groups (success: %d, failed: %d)...", i, numGroups, successCount, errorCount)
		}
	}

	log.Infof("   Link results: %d successful, %d failed", successCount, errorCount)

	if successCount == 0 {
		return fmt.Errorf("failed to link any groups")
	}

	return nil
}

// linkGroup links a single LDAP group to Mattermost
func linkGroup(mattermostURL, token, groupName string) error {
	linkURL := fmt.Sprintf("%s/api/v4/ldap/groups/%s/link", mattermostURL, groupName)

	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest("POST", linkURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Check status code first
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		// Read error response
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("link failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	// Discard response body
	io.Copy(io.Discard, resp.Body)

	return nil
}

// loadConfig loads configuration from YAML file
func loadConfig(configPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return &config, nil
}

// getDefaultConfig returns the default configuration
func getDefaultConfig() *Config {
	return &Config{
		GroupDistribution: []DistributionTier{
			{Percentage: 0.05, UserPercent: 100},
			{Percentage: 0.10, UserPercent: 50},
			{Percentage: 0.15, UserPercent: 20},
			{Percentage: 0.40, UserPercent: 10},
			{Percentage: 0.30, UserPercent: 5},
		},
	}
}

// generateGroups creates groups with configurable distribution from config file
func generateGroups(client *ldap.Client, config *ldap.LDAPConfig, numGroups, numUsers int, distribution []DistributionTier, syncExisting bool, log *logrus.Logger) error {
	// Calculate group and user counts for each tier
	type tier struct {
		groups int
		users  int
		name   string
	}

	var tiers []tier

	for i, dist := range distribution {
		groupCount := int(float64(numGroups) * dist.Percentage)
		if groupCount < 1 {
			groupCount = 1
		}

		userCount := (numUsers * dist.UserPercent) / 100
		if userCount < 1 {
			userCount = 1
		}

		tiers = append(tiers, tier{
			groups: groupCount,
			users:  userCount,
			name:   fmt.Sprintf("Tier %d", i+1),
		})

		log.Infof("   Tier %d: %d groups with %d users each (%.1f%% of groups, %d%% of users)",
			i+1, groupCount, userCount, dist.Percentage*100, dist.UserPercent)
	}

	// Connect to LDAP
	ldapConn, err := client.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to LDAP: %w", err)
	}
	defer ldapConn.Close()

	groupNum := 1
	skippedCount := 0

	// Create groups for each tier in the distribution
	for _, t := range tiers {
		for i := 0; i < t.groups; i++ {
			groupName := fmt.Sprintf("group-%d", groupNum)
			groupDN := fmt.Sprintf("cn=%s,ou=groups,%s", groupName, config.BaseDN)

			// Check if group exists
			exists, err := client.GroupExists(ldapConn, groupDN)
			if err != nil {
				log.Warnf("Failed to check if group %s exists: %v", groupName, err)
			}

			if exists && !syncExisting {
				// Skip existing groups if sync flag is false
				log.Debugf("Group %s already exists, skipping (use --sync-existing-groups to update)", groupName)
				skippedCount++
				groupNum++
				continue
			}

			members := getRandomUsers(numUsers, t.users)

			group := ldap.LDAPGroup{
				Name:     groupName,
				UniqueID: groupName,
				Members:  members,
			}

			if err := client.CreateGroup(ldapConn, group, config); err != nil {
				log.Warnf("Failed to create group %s: %v", groupName, err)
			}
			groupNum++

			if groupNum%10 == 0 || groupNum-1 == numGroups {
				log.Infof("   Created %d/%d groups (skipped: %d)...", groupNum-1, numGroups, skippedCount)
			}
		}
	}

	if skippedCount > 0 {
		log.Infof("   Skipped %d existing groups (use --sync-existing-groups to update them)", skippedCount)
	}

	return nil
}

// getRandomUsers returns a slice of random user IDs
func getRandomUsers(totalUsers, count int) []string {
	if count > totalUsers {
		count = totalUsers
	}

	// Create slice of all user IDs
	allUsers := make([]int, totalUsers)
	for i := 0; i < totalUsers; i++ {
		allUsers[i] = i + 1
	}

	// Shuffle using Fisher-Yates
	for i := len(allUsers) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		allUsers[i], allUsers[j] = allUsers[j], allUsers[i]
	}

	// Take first 'count' users
	selected := make([]string, count)
	for i := 0; i < count; i++ {
		selected[i] = fmt.Sprintf("user-%d", allUsers[i])
	}

	return selected
}
