# LDAP Generator

A Go-based tool for generating LDAP users and groups with custom attributes, based on the battle-tested demo-kit LDAP implementation.

## Features

- ✅ Create LDAP users with configurable custom attributes
- ✅ Generate LDAP groups with configurable distribution
- ✅ Automatic schema management (attributes, object classes, indexes)
- ✅ Link LDAP groups to Mattermost
- ✅ Generate users.txt file for mattermost-load-test-ng
- ✅ Persistent data with proper volume mounts
- ✅ Idempotent operations (safe to run multiple times)

## Building

```bash
# Build binary to ./bin directory
make build

# Or manually
go build -o bin/ldap-generate
```

The binary will be created at `./bin/ldap-generate`.

## Usage

### Setup the OpenLDAP Container

This is designed to work with the below openLDAP container inside of a docker compose file.

```docker
  openldap:
    container_name: openldap
    hostname: openldap
    image: osixia/openldap:1.5.0
    restart: unless-stopped
    environment:
      - LDAP_ORGANISATION=PlanetExpress
      - LDAP_DOMAIN=planetexpress.com
      - LDAP_ADMIN_PASSWORD=GoodNewsEveryone
      - LDAP_CONFIG_PASSWORD=GoodNewsEveryone
      - LDAP_RFC2307BIS_SCHEMA=true
      - LDAP_REMOVE_CONFIG_AFTER_SETUP=false
      - LDAP_TLS=false
    ports:
      - "10389:389"
      - "10636:636"
    volumes:
      - ./volumes/ldap/database:/var/lib/ldap
      - ./volumes/ldap/config:/etc/ldap/slapd.d
    command: ["--copy-service", "--loglevel", "info"]
```

To connect this to Mattermost you will need the below settings / env vars

```bash
      - MM_LDAPSETTINGS_ENABLE=true
      - MM_LDAPSETTINGS_ENABLESYNC=true
      - MM_LDAPSETTINGS_LDAPSERVER=openldap
      - MM_LDAPSETTINGS_LDAPPORT=389
      - MM_LDAPSETTINGS_BASEDN=dc=planetexpress,dc=com
      - MM_LDAPSETTINGS_BINDUSERNAME=cn=admin,dc=planetexpress,dc=com
      - MM_LDAPSETTINGS_BINDPASSWORD=GoodNewsEveryone
      - MM_LDAPSETTINGS_USERFILTER=(objectClass=inetOrgPerson)
      - MM_LDAPSETTINGS_GROUPFILTER=(objectClass=groupOfNames)
      - MM_LDAPSETTINGS_ENABLEADMINFILTER=false
      - MM_LDAPSETTINGS_IDATTRIBUTE=uid
      - MM_LDAPSETTINGS_LOGINIDATTRIBUTE=uid
      - MM_LDAPSETTINGS_USERNAMEATTRIBUTE=uid
      - MM_LDAPSETTINGS_EMAILATTRIBUTE=mail
      - MM_LDAPSETTINGS_FIRSTNAMEATTRIBUTE=givenName
      - MM_LDAPSETTINGS_LASTNAMEATTRIBUTE=sn
      - MM_LDAPSETTINGS_NICKNAMEATTRIBUTE=cn
      - MM_LDAPSETTINGS_POSITIONATTRIBUTE=title
      - MM_LDAPSETTINGS_SYNCSYNCINTERVALMINUTES=60
      - MM_LDAPSETTINGS_MAXPAGESIZE=0
      - MM_LDAPSETTINGS_SKIPRESELECTSYNC=false
      - MM_LDAPSETTINGS_GROUPDISPLAYNAMEATTRIBUTE=cn
      - MM_LDAPSETTINGS_GROUPIDATTRIBUTE=cn
```

### Generate Users and Groups

```bash
# Basic: 100 users with 5 attributes
bin/ldap-generate -users 100 -attributes 5

# With groups: 1000 users, 10 attributes, 50 groups
bin/ldap-generate -users 1000 -attributes 10 -groups 50

# Generate users.txt for load testing
bin/ldap-generate -users 10000 -attributes 10 -users-file
```

### Link Groups to Mattermost

```bash
# Requires admin token
bin/ldap-generate -groups 50 -link-groups -mattermost-token "your-token"

# Or combine with generation
bin/ldap-generate -users 1000 -groups 50 -link-groups \
  -mattermost-token "your-token"
```

## Command Line Options

```
-users int
    Number of users to generate (default 100)

-attributes int
    Number of custom attributes per user (default 5)

-groups int
    Number of groups to generate (default 0)

-sync-existing-groups
    Sync membership for existing groups (default: skip)

-link-groups
    Link LDAP groups to Mattermost (requires -mattermost-token)

-users-file
    Generate users.txt for mattermost-load-test-ng

-users-file-path string
    Output path for users file (default "users.txt")

-config string
    Path to config file (default "config.yaml")

-mattermost-url string
    Mattermost server URL (default "http://localhost:8065")

-mattermost-token string
    Mattermost admin token for linking groups

-url string
    LDAP server URL (default "ldap://localhost:10389")

-basedn string
    Base DN (default "dc=planetexpress,dc=com")

-binddn string
    Bind DN (default "cn=admin,dc=planetexpress,dc=com")

-password string
    Bind password (default "GoodNewsEveryone")

-schema-binddn string
    Schema admin bind DN (default "cn=admin,cn=config")

-schema-password string
    Schema admin password (default "GoodNewsEveryone")
```

## Configuration

Group distribution is configured in `../config.yaml`:

```yaml
group_distribution:
  - group_percent: 10    # 10% of groups
    user_percent: 100    # contain 100% of users

  - group_percent: 5     # 5% of groups
    user_percent: 20     # contain 20% of users

  - user_percent: 5      # Remaining groups contain 5% of users
```

## Schema Management

The tool automatically:
- Creates custom LDAP attributes (`attribute-1` through `attribute-N`)
- Creates auxiliary object class `mattermostCustomAttributes`
- Adds database indexes for performance
- Checks for existing schema and validates compatibility

### Changing Attribute Count

If you need to change the number of attributes:

```bash
docker-compose down
rm -rf volumes/ldap
docker-compose up -d && sleep 20
bin/ldap-generate -users 1000 -attributes 20
```



## Development

```bash
# Install dependencies
go mod download

# Build
make build

# Test with local LDAP
bin/ldap-generate -users 10 -attributes 5
```

## Examples

### Generate 10K users for load testing

```bash
bin/ldap-generate -users 10000 -attributes 15 -groups 500 -users-file
```

Output:
- 10,000 users in LDAP with 15 custom attributes each
- 500 groups with configured distribution
- `users.txt` file for mattermost-load-test-ng

### Link existing groups to Mattermost

```bash
# Get admin token from Mattermost UI first
bin/ldap-generate -groups 500 -link-groups -mattermost-token "abc123..."
```

## Troubleshooting

**"Object class missing required attributes"**
- You changed the attribute count
- Reset schema: `docker-compose down && rm -rf volumes/ldap && docker-compose up -d`

**"Failed to connect to LDAP"**
- Check OpenLDAP is running: `docker-compose ps openldap`
- Wait for startup: `sleep 20` after `docker-compose up`

**Groups not created**
- Check logs for errors
- Verify LDAP connection: `ldapsearch -H ldap://localhost:10389 -x`

## License

Based on the demo-kit LDAP implementation.
