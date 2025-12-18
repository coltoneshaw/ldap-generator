package ldap

import (
	"fmt"

	"github.com/go-ldap/ldap/v3"
	"github.com/sirupsen/logrus"
)

// CreateIndexes adds database indexes for better query performance
func (c *Client) CreateIndexes(config *LDAPConfig) error {
	Log.Info("📊 Adding database indexes for performance...")

	// Connect to schema admin
	ldapConn, err := c.ConnectToSchema(config)
	if err != nil {
		return fmt.Errorf("failed to connect to LDAP schema admin: %w", err)
	}
	defer func() {
		if err := ldapConn.Close(); err != nil {
			Log.WithError(err).Warn("Failed to close LDAP connection")
		}
	}()

	// Find the main database DN
	databaseDN, err := c.findMainDatabaseDN(ldapConn)
	if err != nil {
		return fmt.Errorf("failed to find main database: %w", err)
	}

	Log.WithFields(logrus.Fields{
		"database_dn": databaseDN,
	}).Info("Found main database")

	// Get existing indexes first
	existingIndexes, err := c.getExistingIndexes(ldapConn, databaseDN)
	if err != nil {
		Log.Warnf("Failed to get existing indexes: %v", err)
		existingIndexes = make(map[string]bool)
	}

	// Indexes to add (attribute name -> index config)
	indexes := map[string]string{
		"uniqueMember": "uniqueMember eq",
		"member":       "member eq",
		"cn":           "cn eq,pres,sub",
		"uid":          "uid eq,pres,sub",
	}

	createdCount := 0
	skippedCount := 0
	for attrName, indexConfig := range indexes {
		// Skip if index already exists
		if existingIndexes[attrName] {
			Log.WithFields(logrus.Fields{
				"attribute": attrName,
			}).Debug("Index already exists, skipping")
			skippedCount++
			continue
		}

		modifyRequest := ldap.NewModifyRequest(databaseDN, nil)
		modifyRequest.Add("olcDbIndex", []string{indexConfig})

		if err := ldapConn.Modify(modifyRequest); err != nil {
			// Index might already exist, that's okay
			Log.WithFields(logrus.Fields{
				"index": indexConfig,
				"error": err.Error(),
			}).Debug("Failed to create index (may already exist)")
			skippedCount++
		} else {
			Log.WithFields(logrus.Fields{
				"index": indexConfig,
			}).Debug("Created index")
			createdCount++
		}
	}

	Log.WithFields(logrus.Fields{
		"created": createdCount,
		"total":   len(indexes),
	}).Info("✅ Database indexes configured")

	return nil
}

// getExistingIndexes returns a map of attribute names that already have indexes
func (c *Client) getExistingIndexes(ldapConn *ldap.Conn, databaseDN string) (map[string]bool, error) {
	searchRequest := ldap.NewSearchRequest(
		databaseDN,
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		0, 0, false,
		"(objectClass=*)",
		[]string{"olcDbIndex"},
		nil,
	)

	searchResult, err := ldapConn.Search(searchRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to search for existing indexes: %w", err)
	}

	indexes := make(map[string]bool)
	if len(searchResult.Entries) > 0 {
		indexValues := searchResult.Entries[0].GetAttributeValues("olcDbIndex")
		for _, indexDef := range indexValues {
			// Index format: "attributeName eq,pres,sub" or "attributeName eq"
			// Extract just the attribute name (first word)
			parts := []rune(indexDef)
			attrName := ""
			for _, r := range parts {
				if r == ' ' {
					break
				}
				attrName += string(r)
			}
			if attrName != "" {
				indexes[attrName] = true
			}
		}
	}

	return indexes, nil
}

// findMainDatabaseDN finds the main data database DN
func (c *Client) findMainDatabaseDN(ldapConn *ldap.Conn) (string, error) {
	searchRequest := ldap.NewSearchRequest(
		"cn=config",
		ldap.ScopeSingleLevel,
		ldap.NeverDerefAliases,
		0, 0, false,
		"(objectClass=olcDatabaseConfig)",
		[]string{"dn"},
		nil,
	)

	searchResult, err := ldapConn.Search(searchRequest)
	if err != nil {
		return "", fmt.Errorf("failed to search for databases: %w", err)
	}

	// Look for mdb or hdb database (not frontend or config)
	for _, entry := range searchResult.Entries {
		dn := entry.DN
		// Skip frontend and config databases
		if dn != "olcDatabase={-1}frontend,cn=config" && dn != "olcDatabase={0}config,cn=config" {
			return dn, nil
		}
	}

	return "", fmt.Errorf("no main database found")
}
