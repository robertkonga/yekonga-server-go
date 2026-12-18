# YekongaServer Go

```diff
   __     __  _                                  
   \ \   / / | |                                 
    \ \_/ /__| | _ ___  _ __   __ _  __ _        
     \   / _ \ |/ / _ \| '_ \ /  ' |/  ' |       
      | |  __/   < (_) | | | |  () |  () |       
      |_|\___|_|\_\___/|_| |_|\__  |\__,_|       
                              \____|   SERVER.GO 
```

A comprehensive, production-ready Go server framework that provides out-of-the-box solutions for building scalable backend applications with REST APIs, GraphQL, database abstraction, real-time capabilities, and cloud functions.

## Features

### Core Framework
- **HTTP Server** - Built on Go's standard library with custom routing and middleware support
- **REST API** - Automatic REST API endpoint generation with configurable paths
- **GraphQL** - Full GraphQL support with schema introspection, validation, and execution
- **Real-time Communication** - WebSocket and Socket.IO support for real-time data streaming
- **Cloud Functions** - Serverless-style function execution with trigger and action support
- **Middleware System** - Flexible middleware pipeline for request/response processing

### Database Support
- **Multi-Database Support** - MySQL, MongoDB, and SQL databases
- **Database Abstraction** - Unified interface for different database backends
- **Connection Pooling** - Efficient connection management
- **JSON Data Backup** - Automatic database backup and restore capabilities
- **Query Builder** - Fluent query interface for database operations

### Security
- **JWT Authentication** - Built-in JWT token generation and validation
- **App Keys** - Application-level authentication and authorization
- **CORS Support** - Cross-Origin Resource Sharing configuration
- **SSL/TLS** - Secure HTTPS connections
- **End-to-End Encryption** - Optional payload encryption for the GraphQL routes, REST API and socket queries ([details](#end-to-end-encryption))

### Developer Experience
- **Configuration Management** - JSON-based configuration
- **Logging & Monitoring** - Comprehensive logging system with multiple log levels
- **Static File Serving** - Optimized static file delivery with caching
- **Error Handling** - Centralized error handling and reporting
- **Database Introspection** - Automatic GraphQL schema generation from database structure

### Advanced Features
- **Cron Jobs** - Scheduled task execution
- **Data Models** - Automatic data model generation from database schema
- **Query Charts** - Analytics and data aggregation support
- **OTP & SMS** - One-Time Password and SMS integration
- **AI** - Chat with an AI model (Claude, OpenAI, Gemini, DeepSeek, Meta, Azure OpenAI) from routes, cloud functions and triggers
- **Admin Dashboard** - Built-in admin dashboard support
- **API Documentation** - Auto-generated API playground

---

## Table of Contents

- [Installation](#installation)
- [Getting Started](#getting-started)
- [API Usage Examples](#api-usage-examples)
- [GraphQL](#graphql)
  - [GraphQL Queries](#graphql-queries)
  - [GraphQL Mutations](#graphql-mutations)
  - [GraphQL Subscriptions](#graphql-subscriptions)
- [Tenant Profiles](#tenant-profiles)
- [Permissions](#permissions)
- [Offline Sync (Cloud + Edge)](#offline-sync-cloud--edge)
- [AI](#ai)
- [Helper Functions Reference](#helper-functions-reference)
  - [Type Conversion](#type-conversion)
  - [Type Checking](#type-checking)
  - [String Manipulation](#string-manipulation)
  - [Date & Time](#date-In-time)
  - [Collections & Data Structures](#collections--data-structures)
  - [File Operations](#file-operations)
  - [Network Operations](#network-operations)
  - [Data Validation](#data-validation)
- [Authentication](#authentication)
- [End-to-End Encryption](#end-to-end-encryption)
- [Configuration](#configuration)
- [Project Structure](#project-structure)
- [Testing](#testing)
- [Deployment](#deployment)
- [Troubleshooting](#troubleshooting)
- [Additional Resources](#additional-resources)

---

## Installation

Add the YekongaServer Go package to your project:

```bash
go get github.com/robertkonga/yekonga-server
```

---

## Getting Started

### 1. Create Configuration Files

Create `config.json` in your project root:

```json
{
    "appName": "My YekongaServer App",
    "version": "1.0.0",
    "description": "A powerful backend server",
    "logoUrl": "https://example.com/logo.png",
    "faviconUrl": "https://example.com/favicon.ico",
    "primaryColor": "#1976d2",
    "secondaryColor": "#306da7",
    "darkBackgroundColor": "#033360",
    "appKey": "YOUR_APP_KEY_HERE",
    "masterKey": "YOUR_MASTER_KEY_HERE",
    "enableAppKey": true,
    "connectionId": "default",
    "userIdentifiers": ["email", "phone", "username"],
    "domain": "localhost:8080",
    "protocol": "https",
    "domainAlias": ["api.localhost:8080"],
    "address": "localhost",
    "restApi": "/api",
    "restAuthApi": "/api/auth",
    "tokenKey": "YOUR_TOKEN_SECRET_KEY",
    "pdfInstances": 1,
    "tokenExpireTime": 86400,
    "secureOnly": false,
    "debug": true,
    "cors": true,
    "resetOTP": false,
    "environment": "development",
    "registerUserOnOtp": true,
    "sendOtpToSmsAndWhatsapp": false,
    "endToEndEncryption": false,
    "endToEndEncryptionMode": "legacy",
    "authPlaygroundEnable": true,
    "apiPlaygroundEnable": true,
    "enableDashboard": true,
    "allowCreateFrontend": true,
    "namingConvention": "camelCase",
    "columnNamingConvention": "snake_case",
    "namingConventionOptions": ["camelCase", "snake_case", "PascalCase"],
    "public": ["/api/auth/login", "/api/auth/register"],
    "cloud": "local",
    "logFile": "./logs/app.log",
    "indexTemplate": "./templates/index.html",
    "emailTemplate": "./templates/email.html",
    "googleApiKey": "YOUR_GOOGLE_API_KEY",
    "googleApiKeyAlt": "YOUR_GOOGLE_API_KEY_ALT",
    "googleClientId": "YOUR_GOOGLE_CLIENT_ID",
    "googleClientSecret": "YOUR_GOOGLE_CLIENT_SECRET",
    "globalPassword": "YOUR_GLOBAL_PASSWORD",
    "permissions": {
        "authActions": ["read", "create", "update", "delete"],
        "guestActions": ["read"]
    },
    "graphql": {
        "apiRoute": "/graphql",
        "apiAuthRoute": "/graphql/auth",
        "customTypes": "./graphql/types",
        "customResolvers": "./graphql/resolvers",
        "customAuthTypes": "./graphql/auth-types",
        "customAuthResolvers": "./graphql/auth-resolvers",
        "enabledForClasses": [],
        "disabledForClasses": [],
        "authResolvers": {},
        "authClasses": {},
        "guestResolvers": {},
        "guestClasses": {},
        "authQuery": {
            "user": {},
            "account": {}
        }
    },
    "database": {
        "kind": "mongodb",
        "srv": false,
        "host": "localhost",
        "port": "27017",
        "databaseName": "yekonga_app",
        "username": "root",
        "password": "password",
        "prefix": "",
        "generateId": true,
        "generateIdLength": 24
    },
    "authentication": {
        "saltRound": 10,
        "algorithm": "bcrypt",
        "tokenSecret": "YOUR_TOKEN_SECRET",
        "cryptoJsKey": "YOUR_CRYPTO_KEY",
        "cryptoJsIv": "YOUR_CRYPTO_IV"
    },
    "ports": {
        "secure": false,
        "server": 8080,
        "sslServer": 8443,
        "redis": 6379
    },
    "mail": {
        "smtp": {
            "service": "Gmail",
            "host": "smtp.gmail.com",
            "port": 587,
            "secure": false,
            "from": "noreply@example.com",
            "domain": "example.com",
            "username": "your-email@gmail.com",
            "password": "your-app-password",
            "apiKey": "YOUR_MAIL_API_KEY"
        }
    },
    "adminCredential": {
        "username": "admin",
        "password": "admin@123"
    }
}
```

Create `database.json` with your database schema:

### Database Schema (database.json)

Create `database.json` with your database schema. The database schema uses `yekonga.DatabaseStructureType` which has the following structure:

```
DatabaseStructureType = map[string]map[string]map[string]interface{}
```

#### Structure Explanation

**Level 1**: Collection/Table names (e.g., `Users`, `Posts`, `Profiles`)
**Level 2**: Field names within each collection (e.g., `name`, `email`, `userId`)
**Level 3**: Field properties (type, default, required, options, etc.)

#### Field Properties

| Property | Type | Description |
|----------|------|-------------|
| `type` | string | Data type (String, ID, Date, Boolean, Integer, Float, Text, URL, Any) |
| `default` | any | Default value for the field |
| `required` | bool | Whether field is required |
| `length` | int | Maximum length for string fields |
| `options` | []string | Allowed values for enum fields |
| `foreignKey` | string | Reference to another table (e.g., `User.id`) |
| `protected` | bool | Mask the field in GraphQL answers (`"--protected--"`). It only hides the output: the field can still be used in a `where`, `groupBy` or summary, so someone who may read the record can find its value by filtering on it. Keep a value that must stay secret on a model the API cannot reach |
| `resource` | string | Resource reference for relationships |

#### Example Database Schema

```json
{
    "Users": {
        "userId": {
            "type": "ID",
            "default": null,
            "required": false
        },
        "firstName": {
            "type": "String",
            "default": null,
            "required": false
        },
        "email": {
            "type": "String",
            "default": null,
            "required": false
        },
        "password": {
            "type": "String",
            "default": null,
            "required": false,
            "protected": true
        },
        "role": {
            "type": "String",
            "default": null,
            "required": false,
            "options": ["admin", "user"]
        },
        "isActive": {
            "type": "Boolean",
            "default": false,
            "required": false
        },
        "createdAt": {
            "type": "Date",
            "default": "now",
            "required": false
        }
    },
    "Posts": {
        "postId": {
            "type": "ID",
            "default": null,
            "required": false
        },
        "userId": {
            "type": "ID",
            "default": null,
            "required": false,
            "foreignKey": "User.id"
        },
        "title": {
            "type": "String",
            "default": null,
            "required": false
        },
        "content": {
            "type": "Text",
            "default": null,
            "required": false
        },
        "status": {
            "type": "String",
            "default": "draft",
            "required": false,
            "options": ["draft", "published", "archived"]
        },
        "createdAt": {
            "type": "Date",
            "default": "now",
            "required": false
        },
        "updatedAt": {
            "type": "Date",
            "default": "now",
            "required": false
        }
    }
}
```

#### Supported Data Types

| Type | Description | Example |
|------|-------------|---------|
| `ID` | Unique identifier | Primary key fields |
| `String` | Text with length limit | Names, emails |
| `Text` | Large text without length limit | Content, descriptions |
| `Integer` | Whole numbers | Age, count |
| `Float` | Decimal numbers | Price, rating |
| `Boolean` | True/false values | Active, verified |
| `Date` | Date and time | `createdAt`, `updatedAt` |
| `URL` | URL addresses | Profile images |
| `Any` | Any data type | Flexible fields |

### 2. Initialize the Server

Create `main.go`:

```go
package main

import (
    "github.com/robertkonga/yekonga-server-go/yekonga"
    "log"
)

func main() {
    // Initialize the server with config and database files
    app := yekonga.ServerConfig("./config.json", "./database.json")

    // Your custom routes and handlers here
    app.Get("/", func(req *yekonga.Request, res *yekonga.Response) {
        res.File("./public/index.html")
    })

    app.Get("/api/me", func(req *yekonga.Request, res *yekonga.Response) {
        auth := req.Auth()
        if auth == nil {
            res.Error("unauthorized", 401)
            return
        }
        res.Json(auth.ToMap())
    })

    // Setup static files
    app.Static(yekonga.StaticConfig{
        Directory:   "./public",
        PathPrefix:  "/",
        IndexFile:   "index.html",
    })

    // Start the server
    app.Start(":8080")
}
```

### 3. Run Your Server

```bash
go run main.go
```

---

## API Usage Examples

### Server Initialization Functions

- **`ServerConfig(configFile, databaseFile)`** - Initializes and returns a new server instance
- **`ServerLoad(configFile, databaseFile)`** - Initializes the server and sets the global Server variable

### REST API Routes

```go
// GET request
app.Get("/users", func(req *yekonga.Request, res *yekonga.Response) {
    users := app.ModelQuery("User").Find(nil)
    res.Json(users)
})

// POST request with data
app.Post("/users", func(req *yekonga.Request, res *yekonga.Response) {
    data := req.Body()
    user, err := app.ModelQuery("User").Create(data)
    if err != nil {
        res.Error("failed to create user", 400)
        return
    }
    res.Json(user)
})

// Path parameters
app.Get("/users/:id", func(req *yekonga.Request, res *yekonga.Response) {
    id := req.Param("id")
    user := app.ModelQuery("User").FindById(id)
    if user == nil {
        res.Error("not found", 404)
        return
    }
    res.Json(user)
})

// Query parameters
app.Get("/search", func(req *yekonga.Request, res *yekonga.Response) {
    query := req.Query("q")
    results := app.ModelQuery("User").
        Where("name", "contains", query).
        Find(nil)
    res.Json(results)
})

// PUT request (update)
app.Put("/users/:id", func(req *yekonga.Request, res *yekonga.Response) {
    id := req.Param("id")
    data := req.Body()
    user, err := app.ModelQuery("User").Update(id, data)
    if err != nil {
        res.Error("failed to update user", 400)
        return
    }
    res.Json(user)
})

// DELETE request
app.Delete("/users/:id", func(req *yekonga.Request, res *yekonga.Response) {
    id := req.Param("id")
    err := app.ModelQuery("User").Delete(id)
    if err != nil {
        res.Error("failed to delete user", 400)
        return
    }
    res.Json(map[string]string{"status": "deleted"})
})
```

### Database Queries

```go
// Basic queries
users := app.ModelQuery("User").Find(nil)
user := app.ModelQuery("User").FindById("123")
count := app.ModelQuery("User").Count()

// Filter with conditions
activeUsers := app.ModelQuery("User")
  .Where("status", "=", "active")
  .Find(nil)

// Complex filtering
results := app.ModelQuery("Post")
  .Where("status", "=", "published")
  .Where("views", ">", 100)
  .OrderBy("createdAt", "desc")
  .Take(20)
  .Skip(0)
  .Find(nil)

// Aggregation
total := app.ModelQuery("Post").Count()
avgViews := app.ModelQuery("Post").Average("views")
maxViews := app.ModelQuery("Post").Max("views")
minViews := app.ModelQuery("Post").Min("views")
totalViews := app.ModelQuery("Post").Sum("views")

// Grouping and sorting
grouped := app.ModelQuery("Post")
  .GroupBy("userId")
  .OrderBy("createdAt", "desc")
  .Find(nil)

// Create
newUser, err := app.ModelQuery("User").Create(map[string]interface{}{
  "username": "john_doe",
  "email":    "john@example.com",
  "password": "hashedpassword",
})

// Update
updated, err := app.ModelQuery("User").Update("123", map[string]interface{}{
  "email": "newemail@example.com",
})

// Delete
err := app.ModelQuery("User").Delete("123")
```

---

## GraphQL

YekongaServer Go provides comprehensive GraphQL support with automatic schema generation from your database structure. GraphQL enables efficient data fetching with flexible queries, mutations, and real-time subscriptions.

### GraphQL Schema Generation

The GraphQL schema is automatically generated based on your `database.json` structure. Each collection in your database becomes a GraphQL type with queryable fields.

#### Automatic Types from Database

Based on your database schema, the following types are automatically created:

```graphql
type User {
    userId: ID!
    email: String!
    username: String!
    password: String!
    role: String
    profile: String
    createdAt: String
    updatedAt: String
}

type Post {
    postId: ID!
    userId: ID!
    title: String!
    content: String!
    status: String
    views: Int
    likes: Int
    createdAt: String
    updatedAt: String
}
```

### GraphQL Queries

#### Query Single User

Retrieve a specific user by ID with selected fields:

```graphql
query GetUser {
    user(id: "123") {
        userId
        email
        username
        role
    }
}
```

JavaScript/Go execution:

```go
// Go example with GraphQL query
query := `
    query GetUser {
        user(id: "123") {
            userId
            email
            username
            role
        }
    }
`

result := app.GraphQL(query, nil)
```

#### Query All Users with Filtering

Retrieve multiple users with filters and pagination:

```graphql
query GetAllUsers {
    users(filter: {role: "admin"}, limit: 10, offset: 0) {
        userId
        email
        username
        role
        createdAt
    }
}
```

#### Query Users with Posts (Nested Queries)

Fetch users with their associated posts in a single query:

```graphql
query GetUsersWithPosts {
    users(limit: 5) {
        userId
        username
        email
        posts {
            postId
            title
            status
            views
        }
    }
}
```

#### Query Posts with Author Details

Retrieve posts with nested author information:

```graphql
query GetPostsWithAuthors {
    posts(filter: {status: "published"}, limit: 20) {
        postId
        title
        content
        views
        likes
        createdAt
        author {
            userId
            username
            email
        }
    }
}
```

#### Query with Aggregation

Fetch aggregated post statistics:

```graphql
query PostStatistics {
    posts(filter: {status: "published"}) {
        postId
        title
        views
        likes
    }
    postStats {
        totalPosts
        totalViews
        averageViews
        topPost {
            postId
            title
            views
        }
    }
}
```

#### Query with Search and Sorting

Search posts by title and sort results:

```graphql
query SearchPosts {
    posts(
        search: "golang"
        filter: {status: "published"}
        sort: {field: "views", order: "DESC"}
        limit: 10
    ) {
        postId
        title
        content
        views
        likes
        author {
            username
        }
    }
}
```

### GraphQL Mutations

#### Create User Mutation

Create a new user with provided data:

```graphql
mutation CreateUser {
    createUser(input: {
        username: "newuser"
        email: "newuser@example.com"
        password: "securepassword"
        role: "user"
    }) {
        userId
        username
        email
        role
        createdAt
    }
}
```

Go execution:

```go
mutation := `
    mutation CreateUser {
        createUser(input: {
            username: "newuser"
            email: "newuser@example.com"
            password: "securepassword"
            role: "user"
        }) {
            userId
            username
            email
            role
            createdAt
        }
    }
`

result := app.GraphQL(mutation, nil)
```

#### Create Post Mutation

Create a new post for a user:

```graphql
mutation CreatePost {
    createPost(input: {
        userId: "123"
        title: "Getting Started with GraphQL"
        content: "GraphQL is a query language for APIs..."
        status: "published"
    }) {
        postId
        title
        status
        createdAt
        author {
            username
        }
    }
}
```

#### Update User Mutation

Update user profile information:

```graphql
mutation UpdateUser {
    updateUser(id: "123", input: {
        email: "newemail@example.com"
        role: "moderator"
    }) {
        userId
        username
        email
        role
        updatedAt
    }
}
```

#### Update Post Mutation

Update post status and content:

```graphql
mutation UpdatePost {
    updatePost(id: "post123", input: {
        title: "Updated Title"
        content: "Updated content here..."
        status: "published"
    }) {
        postId
        title
        status
        updatedAt
    }
}
```

#### Delete User Mutation

Delete a user:

```graphql
mutation DeleteUser {
    deleteUser(id: "123") {
        success
        message
    }
}
```

#### Delete Post Mutation

Delete a post:

```graphql
mutation DeletePost {
    deletePost(id: "post123") {
        success
        message
    }
}
```

#### Batch Operations

Create multiple posts in a single mutation:

```graphql
mutation CreateMultiplePosts {
    createPost1: createPost(input: {
        userId: "123"
        title: "First Post"
        content: "Content..."
        status: "published"
    }) {
        postId
        title
    }
    
    createPost2: createPost(input: {
        userId: "123"
        title: "Second Post"
        content: "Content..."
        status: "draft"
    }) {
        postId
        title
    }
}
```

### GraphQL Subscriptions

Real-time subscriptions allow clients to receive updates when data changes.

#### User Created Subscription

Subscribe to new user creations:

```graphql
subscription OnUserCreated {
    userCreated {
        userId
        username
        email
        role
        createdAt
    }
}
```

#### Post Updated Subscription

Subscribe to post updates:

```graphql
subscription OnPostUpdated {
    postUpdated {
        postId
        title
        status
        updatedAt
        author {
            username
        }
    }
}
```

#### Post Status Changed Subscription

Subscribe to specific post status changes:

```graphql
subscription OnPostStatusChanged {
    postStatusChanged(filter: {oldStatus: "draft", newStatus: "published"}) {
        postId
        title
        oldStatus
        newStatus
        updatedAt
    }
}
```

### GraphQL Configuration

Configure GraphQL in `config.json`:

| Property | Type | Description |
|----------|------|-------------|
| `enableGraphql` | Boolean | Enable/disable GraphQL endpoint |
| `graphqlPath` | String | GraphQL endpoint path (default: `/graphql`) |
| `enableIntrospection` | Boolean | Enable schema introspection |
| `enablePlayground` | Boolean | Enable GraphQL playground (default: `/graphql-playground`) |
| `maxQueryDepth` | Integer | Maximum query nesting depth |
| `maxQueryComplexity` | Integer | Maximum query complexity score |
| `timeoutMs` | Integer | Query execution timeout in milliseconds |

Example configuration:

```json
{
    "graphql": {
        "enableGraphql": true,
        "graphqlPath": "/graphql",
        "enableIntrospection": true,
        "enablePlayground": true,
        "maxQueryDepth": 10,
        "maxQueryComplexity": 1000,
        "timeoutMs": 5000
    }
}
```

---

## Middleware

```go
// Request middleware
app.Middleware(func(req *yekonga.Request, res *yekonga.Response) error {
    log.Printf("%s %s", req.Method(), req.URL())
    return nil
}, yekonga.MiddlewareTypeRequest)

// Authentication middleware
app.Use(func(req *yekonga.Request, res *yekonga.Response) error {
    // Skip auth for public routes
    if strings.HasPrefix(req.URL(), "/api/auth/") {
        return nil
    }

    auth := req.Auth()
    if auth == nil {
        res.Error("unauthorized", 401)
        return fmt.Errorf("unauthorized")
    }
    return nil
})

// Custom validation middleware
app.Use(func(req *yekonga.Request, res *yekonga.Response) error {
    contentType := req.Header("Content-Type")
    if req.Method() == "POST" && contentType == "" {
        res.Error("Content-Type header required", 400)
        return fmt.Errorf("missing content-type")
    }
    return nil
})
```

### Cloud Functions

```go
// Define a basic cloud function
app.Define("sendWelcomeEmail", func(data interface{}, rc *yekonga.RequestContext) (interface{}, error) {
    // Email sending logic
    return map[string]string{"status": "sent"}, nil
})

// Database trigger - after finding records
app.AfterFind("User", nil, nil, func(rc *yekonga.RequestContext, qc *yekonga.QueryContext) (interface{}, error) {
    // Process user records after fetch
    users := qc.Data
    // Add computed fields, mask sensitive data, etc.
    return users, nil
})

// Database trigger - before creating
app.BeforeCreate("User", func(rc *yekonga.RequestContext, qc *yekonga.QueryContext) (interface{}, error) {
    data := qc.Data
    // Validate data before insert
    // Hash passwords, set defaults, etc.
    return data, nil
})

// Database trigger - after updating
app.AfterUpdate("User", func(rc *yekonga.RequestContext, qc *yekonga.QueryContext) (interface{}, error) {
    // Log updates, send notifications, etc.
    return qc.Data, nil
})
```

#### Narrowing a read from a trigger

A `BeforeFind` (or `BeforeDelete`) trigger narrows a query by what it returns: `false` refuses it, and a map is merged into the query's `where` **key by key**. A key the caller also filtered on is replaced, so a trigger that returns `{"id": ownId}` answers a caller who asked for another record with the trigger's record, not with nothing.

To add a condition and keep the caller's, return `qc.AndFilter(...)`. The record must then match both:

```go
app.BeforeFind("Employee", nil, nil, func(rc *yekonga.RequestContext, qc *yekonga.QueryContext) (interface{}, error) {
    if rc == nil || rc.Auth == nil {
        return false, errors.New("sign in first")
    }

    // Only the reader's own record, whatever else was asked for.
    return qc.AndFilter(datatype.DataMap{"userId": datatype.DataMap{"equalTo": rc.Auth.UserId}}), nil
})
```

`AndFilter` puts the condition under the where's `AND`, next to any the caller sent. The local file store has no `AND`; there a trigger returns the condition itself.

A trigger is told who is asking by `rc`. `rc` is nil for a query server code makes without a request (`app.ModelQuery(...)` in a cron job, for instance). A query made for a client always carries its request, including the ones the framework makes on the client's behalf: relation fields, relation filters and the labels of a chart.

### Scheduled Tasks (Cron Jobs)

```go
import "time"

// Run every 24 hours
app.RegisterCronjob("daily-cleanup", 24*time.Hour, func(app *yekonga.YekongaData, t time.Time) {
    log.Println("Running cleanup job at", t)
    // Cleanup database, delete old records, etc.
})

// Run every hour
app.RegisterCronjob("hourly-stats", time.Hour, func(app *yekonga.YekongaData, t time.Time) {
    log.Println("Updating statistics at", t)
})

// Run every minute
app.RegisterCronjob("check-notifications", time.Minute, func(app *yekonga.YekongaData, t time.Time) {
    // Process notifications, send alerts, etc.
})

// Run at specific times
app.RegisterCronjobAt(
    "daily-report",
    yekonga.JobFrequencyDaily,
    time.Now().Add(24*time.Hour),
    func(app *yekonga.YekongaData, t time.Time) {
        log.Println("Daily report generated at", t)
    },
)
```

### Static File Serving

```go
// Serve static files from public directory
app.Static(yekonga.StaticConfig{
    Directory:   "./public",
    PathPrefix:  "/public",
    IndexFile:   "index.html",
    Extensions:  []string{".html", ".css", ".js", ".jpg", ".png", ".gif"},
    CacheMaxAge: 3600, // Cache for 1 hour
})

// Multiple static directories
app.Static(yekonga.StaticConfig{
    Directory:   "./assets",
    PathPrefix:  "/assets",
    CacheMaxAge: 86400, // Cache for 1 day
})

app.Static(yekonga.StaticConfig{
    Directory:   "./uploads",
    PathPrefix:  "/downloads",
    CacheMaxAge: 0, // No caching
})
```

### Error Handling

```go
app.Get("/products/:id", func(req *yekonga.Request, res *yekonga.Response) {
    id := req.Param("id")
    if id == "" {
        res.Error("id required", 400)
        return
    }

    product := app.ModelQuery("Product").FindById(id)
    if product == nil {
        res.Error("not found", 404)
        return
    }

    res.Status(200)
    res.Header("Content-Type", "application/json")
    res.Json(product)
})
```

---

## Tenant Profiles

With `hasTenant`, each tenant is reached on its own domain. `hasTenantProfile` adds a level below that: a tenant (an agency, say) can have several **profiles** (its brands or branches), each on its own domain. A request on a profile's domain is served as the profile's tenant and bound to that profile.

```json
{
  "hasTenant": true,
  "hasTenantProfile": true
}
```

A profile is a record of the built-in `Profile` model with a `tenantId`. Like a tenant, it's found by any of four fields, each holding a full host name:

```go
app.ModelQuery("Profile").Create(datatype.DataMap{
    "tenantId":     agencyId,
    "name":         "Brand A",
    "subdomain":    "brand-a.agency.com", // a host under the tenant's domain
    "customDomain": "brand-a.com",        // or the profile's own domain
})
```

| Request host | Tenant | Profile |
|--------------|--------|---------|
| `agency.com` (the tenant's `domain`, `subdomain`, `customDomain` or `customSubdomain`) | the agency | none |
| `brand-a.agency.com`, `brand-a.com` (a profile's) | the agency | Brand A |
| anything else | none: `404 Tenant not found` | none |

In a handler, middleware, trigger or cloud function:

```go
app.Get("/about", func(req *yekonga.Request, res *yekonga.Response) {
    tenantId := req.TenantId()   // the agency, on any of its hosts
    profileId := req.ProfileId() // "" unless the host is one of its profiles'
    profile := req.Profile()     // the Profile record, or nil

    res.Json(datatype.DataMap{"tenantId": tenantId, "profileId": profileId, "name": profile["name"]})
})
```

- `GET /tenant`, `GET /tenant-config` and the web config include `profileId` and `profileName` on a profile's host, so a front end knows where it landed before anyone signs in.
- Signing in on a profile's domain puts that profile in the access and refresh tokens (`Auth().ProfileID`), whichever profile the user would otherwise sign in with. A token is only valid on the domain it was issued for, so a session on one profile's domain can't be replayed on another's.
- `req.SetProfile(profile)` binds a request yourself, from an init middleware (`app.Middleware(fn, yekonga.InitMiddleware)`), when the profile comes from something other than the host. Check that the profile belongs to `req.TenantId()` before binding it.

Rules for the hosts:

- Tenants are matched before profiles, so a profile can't take over a tenant's host.
- The server's own `domain` and `domainAlias` never resolve to a profile.
- A profile without a `tenantId` (the personal profile every user gets) never resolves.
- Hosts are cached for `cache.tenantSeconds` (30s by default), misses included. Writes to `Profile` or `Tenant` made through `ModelQuery` clear the cache at once.

### A profile's own settings

A tenant's settings are its `TenantConfig` record. A profile can have a `ProfileConfig` record with the same fields; on that profile's domains, every setting it sets replaces the tenant's. Anything it leaves out stays the tenant's, and the tenant's own domains and its other profiles are unaffected.

```go
app.ModelQuery("ProfileConfig").Create(datatype.DataMap{
    "tenantId":     agencyId,
    "profileId":    brandAId,
    "defaultTheme": "darkTheme",
    "lightTheme": map[string]interface{}{
        "logo":     "/uploads/brand-a.png",
        "semantic": map[string]interface{}{"primary": "#ff0000"},
    },
})
```

| Setting | On the profile's domains |
|---------|--------------------------|
| `lightTheme`, `darkTheme`, `websiteConfig` | merged key by key, however deep: the profile above gets its own logo and primary colour and keeps the rest of the tenant's theme |
| `defaultTheme`, `language`, `publicCanRegister`, `hasMembership` | the profile's value |
| `smtp`, `sms`, `whatsapp` | the profile's, taken whole, so one account's credentials are never mixed with another's |
| `payment` | not overridden: payments use the tenant's gateways |

A setting that is `null`, `""` or an empty object isn't set, so a form saved with a field left blank doesn't blank the tenant's value; `false` is a value. The result is what `req.Tenant()`, `GET /tenant-config`, `/theme.css` and the web config give on that host, so existing front ends pick the profile's theme up without changes. A change to a `ProfileConfig` made through `ModelQuery` applies at once.

Like `TenantConfig`, `ProfileConfig` holds gateway credentials, so it gets the same default `BeforeFind` protection as the other built-in tenant models.

### Who can change a profile's domains

A host belongs to one tenant or one profile. A create or update that gives a profile a host is refused when the host is the server's own, a tenant's or another profile's, and a tenant can't take a host a profile has. Hosts are stored trimmed and in lower case. Hosts can't be set with an import.

From a client (GraphQL, or any query that has the request), giving a profile a host, taking one away, or moving a profile that has hosts to another tenant also needs the caller to be one of:

- the tenant's owner (`Tenant.userId`) or one of its administrators (an active `TenantUser` with role `admin`), for every tenant involved;
- a system administrator (a user with role `admin`);
- a request with the master key.

Anyone else gets `only an administrator of the tenant can change a profile's domains`. Everything else about a profile stays editable as before, and saving a form that sends the domain back unchanged isn't a change. Code that runs without a request (`app.ModelQuery("Profile")` in a cron job or at startup) isn't restricted in who, only in which hosts.

Only writes made after `hasTenantProfile` is on are checked. Look for hosts that two records already share before turning it on.

### Data per profile

A model in `database.json` with a `profileId` field is per profile. On a profile's domain it's scoped to that profile the way a model with `tenantId` is scoped to the tenant:

```json
"products": {
  "tenantId":  { "type": "ID", "foreignKey": "Tenant.id" },
  "profileId": { "type": "ID", "foreignKey": "Profile.id" },
  "name":      { "type": "String" }
}
```

| Request host | Reads, updates, deletes | Creates and imports |
|--------------|-------------------------|---------------------|
| a profile's (`brand-a.com`) | that profile's records only, whatever `profileId` the client filters by | stamped with that profile, whatever `profileId` the client sends |
| the tenant's own (`agency.com`) | every profile's records of the tenant | `profileId` as sent |

This covers the generated GraphQL API (relations included) and every `ModelQuery` that has the request: `app.ModelQuery("Product").SetRequest(req, res)` in your own routes, and the queries cloud functions and triggers are handed. An update on a profile's domain can't move a record to another profile.

- Models without a `profileId` (a tenant-wide category list, say) are shared by the tenant's profiles.
- The framework's own models (`RefreshToken`, `Payment`, `AuditTrail`, ...) are never scoped by profile, though many record a `profileId`.
- The profile is the one the request landed on, not the signed-in user's: on the tenant's own domain nothing is scoped by profile, whoever is signed in. Limit what a user sees there with permissions or a trigger.
- `ModelQuery("Product").SetRequest(req, res).SkipProfile()` reads across the tenant's profiles from a profile's domain; `SkipTenant()` implies it. In a trigger, `ClearProfileId()` also removes the filter already added. A query without a request isn't scoped at all.
- Records created before a model had a `profileId`, or on the tenant's domain without one, belong to no profile: they show on the tenant's domain only.

---

## Permissions

With `permissions.enforce` on, every model action a client asks for is checked against what its user may do, before it runs. Off (the default), nothing is checked.

```json
"permissions": {
  "enforce": true,
  "moduleName": "events",
  "guestActions": ["events:venue:view"]
}
```

**What is checked.** The generated GraphQL API, the REST API (`/api/...`) and the socket `graphql-request` event: relations, counts, sums, charts, downloads and imports included. Queries your own code makes (`app.ModelQuery(...)` in routes, cloud functions, triggers and cron jobs) are not, so server logic keeps working whoever calls it. To have one checked, add `.Authorize()`:

```go
app.ModelQuery("Ticket").SetRequest(req, res).Authorize().Find(nil)
```

The framework's own models (`User`, `Profile`, `Payment`, ...) aren't covered: they keep the protection they have.

### Codes

A permission is a code, `<module>:<model>:<action>`: `events:event:update`, `promo:fieldOfficer:view`. The model is its singular name in camelCase; the action is one of:

| Model action | Code action |
|--------------|-------------|
| find, count, sum, summary, chart, download | `view` |
| create, import of a new record | `create` |
| update, import over an existing record | `update` |
| delete | `delete` |

A user who holds the code can do that to every record their tenant and profile let them see. If a module has no `:update` codes, let `create` stand for it: `"actionCodes": {"update": ["update", "create"]}`.

Where the codes come from:

- **On the authorization server**: the user's `AuthUserPermission` records in the request's tenant, and the codes of the groups those records put the user in (`AuthGroupPermission`). A record without a `profileId` counts on every profile of the tenant; one with a `profileId` only when the session is on that profile.
- **On any other server**: the `permissions` claim of the access token, which the authorization server fills at login, refresh and `switchAccount` with the codes for the session's profile.
- `authActions` for every signed-in user, `guestActions` for a request without one.

Not checked at all: a request with the master key, and a system administrator's. The tenant's owner and administrators (`TenantUser` with role `admin`), and holders of `access:all`, may do everything in their tenant.

### One record, and what belongs to it

Someone without a model's codes can be given a single record: one event, one project, one order.

```go
app.GrantEntry(tenantId, "", userId, "Event", eventId, []string{yekonga.PermissionUpdate})
app.RevokeEntry(tenantId, "", userId, "Event", eventId)
```

The second argument is a profile: `""` grants it on every profile of the tenant. Grants are `AuthEntryPermission` records, on every server.

| The grant has | On the record itself | On records that belong to it |
|---------------|----------------------|------------------------------|
| any action | view | view |
| `update` | view, update | view, create, update, delete |
| `delete` | view, delete | view |

No grant lets a new record of the granted model be made.

"Belongs to" is read from the foreign keys in `database.json`, two keys away by default (`relationDepth`):

```
Ticket.eventId                      -> Event      the manager of an event works with its tickets
TicketScan.ticketId -> Ticket.eventId -> Event    ... and with the scans of those tickets
```

- A read, update or delete under a grant is narrowed to those records, whatever filter the client sends. A create or an import has to put the record under a granted one, and an update can't move it out.
- Foreign keys to the framework's models (`tenantId`, `userId`, `profileId`) aren't followed.
- The second key costs one lookup per request. Past `relationLookupLimit` records that path is given up, with a warning in the log: give the far model the record's id (`eventId`) instead.
- Only a tenant's administrators can change grants through the API; everyone else sees their own.

If a service already records who manages what, feed it in instead of copying it:

```go
app.PermissionResolver(func(rc *yekonga.RequestContext, p *yekonga.UserPermissions) {
    if rc.Auth == nil || rc.Auth.ID == "" {
        return // a guest
    }

    managed := app.ModelQuery("EventManager").SetRequestContext(rc).SkipBeforeCommit().
        Find(datatype.DataMap{"userId": rc.Auth.ID, "isActive": true})

    for _, row := range *managed {
        p.AddEntry("Event", helper.GetValueOfString(row, "eventId"), yekonga.PermissionUpdate)
    }
}, "EventManager")
```

The models named after the function are the ones it reads: a write to one drops the cached permissions. The result is cached per tenant, profile and user, so it shouldn't depend on anything else about the request.

### When a request is refused

- A write answers `status: false` with `Permission denied: ...` as its message.
- A read answers empty (`[]`, `null`, `0`), as a vetoing `BeforeFind` trigger does. The reason is on `query.VetoReason()` and logged once per model.

### In your own code

Custom actions, cloud functions and routes aren't model actions, so ask:

```go
if !req.Can("events:report:export") { ... }
if !req.CanEntry("Event", eventId, yekonga.PermissionUpdate) { ... } // by code, or by a grant on that event
permissions := req.Permissions() // codes and grants; nil for the master key or a system administrator
```

### Cache

What a user may do is resolved once and reused for `cache.permissionSeconds` (10s by default), per tenant, profile and user. Writes through `ModelQuery` to the permission records, to grants, to `Tenant`/`TenantUser` and to a resolver's models drop it at once; the time only bounds changes made elsewhere (another instance, or the database directly). After changing anything else a resolver reads, call `app.ClearPermissionCache()`.

---

## Offline Sync (Cloud + Edge)

One app can run in two places at once and keep both copies of the data in step:

- **Cloud** (`sync.role: "cloud"`): the central server. It serves every tenant online, including tenants that only ever work online.
- **Edge** (`sync.role: "edge"`): the same app installed on a server at a tenant's premises, holding only that tenant's data. People on the local network keep working when the internet is down. Desktop and web clients talk to the edge on the LAN, or to the cloud from anywhere.

The edge always starts the connection, so it needs no public address. Each round it downloads its data the first time, pushes its own changes, then pulls the cloud's. A round runs every `intervalSeconds` and a few seconds after a local write. While the cloud is unreachable, rounds fail quietly and resume where they stopped once it's back.

### How it works

- Every write made through `ModelQuery` (REST, GraphQL, cloud functions, triggers, cron jobs) to a synced model goes into a `SyncChange` log with a copy of the record. The log is what gets exchanged, so writes made straight to the database, bypassing the framework, aren't synced.
- Records keep their ObjectIDs everywhere, so records created offline on two sides never clash.
- Changes are merged **field by field**: if the edge changed `grade` and the cloud changed `notes`, both survive. If both changed the same field, the later change wins (a hybrid logical clock orders changes across servers, so keep server clocks roughly right with NTP). With `strategy: "manual"` the local value is kept and the other one is saved in `SyncConflict` for an admin to review.
- A delete loses to a later change to the same record, and the other way round.
- Received changes don't run triggers again: their side effects (SMS, emails, derived writes) already happened where the change was made, and derived writes arrive as changes of their own.

### What each edge gets (scope)

| Scope | Default for | An edge gets |
|-------|-------------|--------------|
| `tenant` | models with a `tenantId` field | its tenant's records |
| `tenantSelf` | `Tenant` | its own tenant record |
| `relation` | `User` (through `TenantUser.userId`) | records linked to its tenant. Password hashes come too, so users can sign in offline. A user linked later comes down with the link |
| `global` | models without `tenantId` | every record |

The cloud checks every pushed change: an edge can't change another tenant's records, and the tenant id is always set from its credentials.

### Who can write (owner)

`any` (the default for tenant data) lets both sides write. `cloud` makes a model read-only on edges: this is the default for the tenant record, billing, and `global` models (an edge changing them would change them for every tenant). `edge` makes a model read-only on the cloud for tenants that run an edge; tenants without one can still edit it online.

Not synced by default, because they belong to one server: `RefreshToken`, `LoginAttempt`, `UserVerification`, `IpAccessRule`, `SocketMessage`, `UserDeviceCommand`, `PaymentProviderRequest`, `AuditTrail`. List one in `sync.models` to sync it anyway. Each side issues its own login tokens.

### Setting up

1. On the cloud, turn sync on:

```json
"sync": { "enabled": true, "role": "cloud" }
```

2. Register each edge on the cloud, from Go or over HTTP with the master key. The key is shown once; only its hash is stored.

```go
nodeId, nodeKey, err := app.CreateSyncNode(tenantId, "Main office")
```

```bash
curl -X POST https://app.example.com/sync/nodes -H "master-key: $MASTER_KEY" \
  -H "Content-Type: application/json" -d '{"tenantId": "...", "name": "Main office"}'
```

3. Install the same app on the edge server, with its own database and:

```json
"sync": {
  "enabled": true,
  "role": "edge",
  "upstreamUrl": "https://app.example.com",
  "nodeId": "<nodeId>",
  "nodeKey": "<nodeKey>",
  "tenantId": "<tenantId>",
  "models": {
    "Invoice": { "owner": "cloud" },
    "Mark": { "strategy": "manual" }
  }
}
```

Give the cloud the same `models` settings. On the edge, requests on hosts that match no tenant domain (the LAN address) are served as `tenantId`.

To cut an edge off (a lost or replaced server), call `app.SetSyncNodeActive(nodeId, false)` on the cloud. Its requests are then refused; register a new node for the replacement.

### On the edge

```go
app.SyncNow()              // start a round now, e.g. from a "sync" button
err := app.SyncOnce()      // run a round and wait for it
status := app.SyncStatus() // online, lastSyncAt, lastError, pending, openConflicts
```

`GET /sync/status` returns the same to signed-in users, for an "offline, 12 changes pending" indicator.

---

## File Uploads

`POST /upload` (one file, form field `file`) and `POST /upload-files` (several, form field `files`) take `multipart/form-data` and return `{"status": "success", "files": ["<url>", ...]}`. PNG, JPEG and WebP images are resized to 1400px wide and saved as `.webp`.

Where the files go is set by `storage` in `config.json`:

```json
"storage": {
  "driver": "googleDrive",
  "googleDrive": {
    "keyFile": "./service-keys.json",
    "folderId": "<drive folder id>",
    "public": false
  }
}
```

| Field | Meaning |
|-------|---------|
| `driver` | `local` (the default) saves to `public/uploads` and returns `/uploads/<name>` URLs. `googleDrive` uploads to Google Drive and returns `/download/drive/<fileId>.<ext>` URLs |
| `googleDrive.keyFile` | Google service-account JSON key, looked up next to the executable and then in the working directory. Empty = `service-keys.json` |
| `googleDrive.folderId` | Drive folder uploads go under. Share it with the service account's email (a service account has no storage of its own) |
| `googleDrive.public` | Also make each file readable by anyone with its Drive link |

Each tenant's uploads go into its own folder inside `folderId`, named `<tenant name> (<tenantId>)` and created on the tenant's first upload. The folder is tagged with the tenant ID in its Drive `appProperties` and found again by that tag, so renaming it in Drive is safe. If it is deleted, the next upload creates a new one. Uploads on a request with no tenant go straight into `folderId`.

`GET /download/drive/:fileId` streams a Drive file through the server, so the Drive files don't need to be public. It is shown in the browser by default; add `?download` to save it, or `?title=report.pdf` to save it under that name.

From Go, the same Drive calls are in the helper package: `helper.UploadGoogleDrive`, `helper.CreateGoogleDriveFolder`, `helper.ShareGoogleDriveFile` and `helper.DownloadGoogleDrive`.

---

## AI

The server can talk to an AI model from routes, cloud functions and triggers. It is set up by `apiGateway.ai` in `config.json`:

```json
"apiGateway": {
  "ai": {
    "provider": "anthropic",
    "apiKey": "<api key>",
    "model": "claude-opus-5-5",
    "system": "You are the assistant of the Acme shop.",
    "maxTokens": 16000,
    "effort": "medium"
  }
}
```

| Field | Meaning |
|-------|---------|
| `provider` | One of the providers below (`anthropic` when empty), or one you added with `ai.RegisterFactory` |
| `apiKey` | The provider's API key. Empty = the provider's environment variable (see below) |
| `baseURL` | Overrides the provider's API endpoint. Required for `microsoft` |
| `model` | Model used when a request names none. Only `anthropic` has a default (`claude-opus-5-5`); for the others set it here or on each request |
| `system` | System prompt used when a request sets none |
| `maxTokens` | Max tokens per reply; 0 = 16000 on `anthropic`, the provider's own default on the others |
| `effort` | How hard the model works on a reply: `low`, `medium`, `high`, `xhigh` or `max`. Empty = the model's default. A model that doesn't support the level rejects the request |
| `disableFallback` | `anthropic` only. By default, a request the model declines for safety reasons is retried by the API on the model Anthropic recommends (on the models that support it). Set this to turn that off, e.g. when `baseURL` points at a proxy that rejects the `fallbacks` parameter |

| `provider` | Service | API key environment variable | Notes |
|------------|---------|------------------------------|-------|
| `anthropic` | Claude (Anthropic API) | `ANTHROPIC_API_KEY` | |
| `openai` | OpenAI API | `OPENAI_API_KEY` | |
| `google` | Gemini API | `GEMINI_API_KEY` | `effort` `max` is sent as `xhigh` |
| `deepseek` | DeepSeek API | `DEEPSEEK_API_KEY` | |
| `meta` | Meta Model API | `MODEL_API_KEY` | |
| `microsoft` | Azure OpenAI | `AZURE_OPENAI_API_KEY` | `baseURL` is your resource's endpoint, `https://<resource>.openai.azure.com/openai/v1`, and `model` is the deployment name. `effort` `max` is sent as `xhigh` |

One provider is active at a time. For example, DeepSeek:

```json
"apiGateway": {
  "ai": {
    "provider": "deepseek",
    "apiKey": "<deepseek api key>",
    "model": "deepseek-flash"
  }
}
```

```go
import "github.com/robertkonga/yekonga-server-go/gateway/ai"

app.Post("/ask", func(req *yekonga.Request, res *yekonga.Response) {
    ctx := req.HttpRequest.Context() // stops the call when the client disconnects

    // One prompt in, the reply's text out
    text, err := app.AIAsk(ctx, "Write a one-line welcome message")

    // A conversation, with per-request overrides of the config
    reply, err := app.AIChat(ctx, ai.ChatRequest{
        System: "Answer in Swahili.",
        Messages: []ai.Message{
            {Role: ai.RoleUser, Content: "Hi"},
            {Role: ai.RoleAssistant, Content: "Habari! Nikusaidie nini?"},
            {Role: ai.RoleUser, Content: "What are your opening hours?"},
        },
    })
    // reply.Text, reply.Model, reply.StopReason, reply.Usage

    // The same, receiving the reply piece by piece as it is written
    reply, err = app.AIChatStream(ctx, request, func(text string) {
        // e.g. forward text over a socket
    })
})
```

`reply.StopReason` is `end_turn` for a complete reply and `max_tokens` when it was cut short by `maxTokens`, whichever provider answered. Errors to check with `errors.Is` / `errors.As`:

| Error | Meaning |
|-------|---------|
| `ai.ErrRefused` | The model declined to answer. The reply is still returned, with `RefusalCategory` set when the provider gives a reason |
| `*ai.ProviderError` | The provider's API rejected the call: `HTTPStatus`, `Type`, `Message`, and `Retryable()` (rate limited or a server error) |
| `ai.ErrInvalidRequest` | No messages, an empty message, a role other than `user` / `assistant`, or no model on a provider without a default |

`app.AI()` returns the provider itself (`ai.Provider`). To use another AI service, implement `ai.Provider` and register it before the first call; `provider` in the config then selects it:

```go
ai.RegisterFactory("myprovider", func(cfg ai.Config) (ai.Provider, error) {
    return &MyProvider{config: cfg}, nil
})
```

---

## Helper Functions Reference

The helper package provides 120+ utility functions for common operations.

### Type Conversion

#### `ToInt(value interface{}) int`
Converts a value to an integer.
```go
result := helper.ToInt("42")           // 42
result := helper.ToInt(3.14)           // 3 (truncated)
result := helper.ToInt("invalid")      // 0 (default)
```

#### `ToFloat(value interface{}) float64`
Converts a value to a float64.
```go
result := helper.ToFloat("3.14")       // 3.14
result := helper.ToFloat(42)           // 42.0
result := helper.ToFloat("invalid")    // 0.0 (default)
```

#### `ToJson(data interface{}) string`
Converts any data structure to a JSON string with indentation.
```go
data := map[string]interface{}{"name": "John", "age": 30}
json := helper.ToJson(data)
// Returns formatted JSON string
```

#### `ToByte(data interface{}) []byte`
Converts data to a byte slice (JSON marshaled).
```go
data := map[string]interface{}{"name": "John"}
bytes := helper.ToByte(data)
// Returns: []byte(`{"name":"John"}`)
```

#### `ToMap[T any](data interface{}) map[string]T`
Generic function to convert data to a typed map.
```go
result := helper.ToMap[string](jsonData)
result := helper.ToMap[int](jsonData)
result := helper.ToMap[interface{}](jsonData)
```

#### `ToMapList[T any](data interface{}) []map[string]T`
Converts a slice of objects to a slice of typed maps.
```go
records := helper.ToMapList[interface{}](jsonArray)
// Returns: []map[string]interface{}
```

#### `ToList[T any](data interface{}) []T`
Converts an array-like structure to a typed slice.
```go
users := helper.ToList[User](jsonArray)
numbers := helper.ToList[int](jsonArray)
```

#### `ToInterface(data interface{}) (interface{}, error)`
Converts data to interface{} with error handling.
```go
result, err := helper.ToInterface(data)
if err != nil {
    log.Println("Conversion failed:", err)
}
```

#### `ConvertTo[T any](data interface{}) (T, error)`
Generic type conversion with error handling. Useful for converting maps to structs.
```go
type User struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

user, err := helper.ConvertTo[User](data)
if err != nil {
    log.Println("Conversion failed:", err)
}
```

#### `ConvertToDataMap(data map[string]interface{}) datatype.DataMap`
Converts a map to a DataMap type.
```go
dataMap := helper.ConvertToDataMap(myMap)
```

### Type Checking

#### `IsMap(data interface{}) bool`
Checks if data is a map type (supports multiple map types).
```go
if helper.IsMap(data) {
    // Handle map
}
```

#### `IsSlice(v interface{}) bool`
Checks if data is a slice.
```go
if helper.IsSlice(data) {
    // Handle slice
}
```

#### `IsList(v interface{}) bool`
Alias for `IsSlice()`. Checks if data is a list/slice.
```go
if helper.IsList(data) {
    // Handle list
}
```

#### `IsArray(v interface{}) bool`
Alias for `IsSlice()`. Checks if data is an array.
```go
if helper.IsArray(data) {
    // Handle array
}
```

#### `IsEmpty(value interface{}) bool`
Checks if a value is empty (nil, empty string, empty slice/map).
```go
if helper.IsEmpty(value) {
    // Value is empty
}
```

#### `IsNotEmpty(value interface{}) bool`
Checks if a value is not empty.
```go
if helper.IsNotEmpty(value) {
    // Value has content
}
```

#### `IsNumeric(value interface{}) bool`
Checks if a value is numeric (int, float, or numeric string).
```go
if helper.IsNumeric("123") {
    // It's numeric
}
```

#### `IsPointer(v interface{}) bool`
Checks if a value is a pointer.
```go
if helper.IsPointer(data) {
    // It's a pointer
}
```

#### `IsSliceOfMapStringInterface(v interface{}) bool`
Checks if data is a slice of map[string]interface{}.
```go
if helper.IsSliceOfMapStringInterface(data) {
    // It's a slice of maps
}
```

### Identifier Checking

#### `IsUsernameIdentifier() bool`
Checks if "username" is a configured user identifier.
```go
if helper.IsUsernameIdentifier() {
    // Username is enabled as identifier
}
```

#### `IsPhoneIdentifier() bool`
Checks if "phone" is a configured user identifier.
```go
if helper.IsPhoneIdentifier() {
    // Phone is enabled as identifier
}
```

#### `IsEmailIdentifier() bool`
Checks if "email" is a configured user identifier.
```go
if helper.IsEmailIdentifier() {
    // Email is enabled as identifier
}
```

#### `IsWhatsappIdentifier() bool`
Checks if "whatsapp" is a configured user identifier.
```go
if helper.IsWhatsappIdentifier() {
    // WhatsApp is enabled as identifier
}
```

### String Manipulation

#### `ToCamelCase(s string) string`
Converts a string to camelCase.
```go
result := helper.ToCamelCase("hello_world")      // helloWorld
result := helper.ToCamelCase("hello-world")      // helloWorld
```

#### `ToUnderscore(text string) string`
Converts a string to snake_case.
```go
result := helper.ToUnderscore("helloWorld")      // hello_world
result := helper.ToUnderscore("HelloWorld")      // hello_world
```

#### `CamelToSnake(s string) string`
Converts camelCase or PascalCase to snake_case.
```go
result := helper.CamelToSnake("helloWorld")      // hello_world
result := helper.CamelToSnake("HelloWorld")      // hello_world
```

#### `ToVariable(s string) string`
Converts a string to a valid variable name (camelCase, lowercase first letter).
```go
result := helper.ToVariable("HelloWorld")        // helloWorld
result := helper.ToVariable("hello_world")       // helloWorld
```

#### `ToTitle(s string) string`
Converts a string to title case with spaces.
```go
result := helper.ToTitle("hello_world")          // Hello World
result := helper.ToTitle("helloWorld")           // Hello World
```

#### `ToSlug(s string) string`
Converts a string to a URL-friendly slug.
```go
result := helper.ToSlug("Hello World")           // hello-world
result := helper.ToSlug("Hello-World")           // hello-world
```

#### `ToString(s interface{}) string`
Converts any value to its string representation.
```go
result := helper.ToString(123)                   // "123"
result := helper.ToString(true)                  // "true"
```

#### `Pluralize(word string) string`
Converts a singular noun to plural form.
```go
result := helper.Pluralize("cat")                // cats
result := helper.Pluralize("box")                // boxes
result := helper.Pluralize("city")               // cities
```

#### `Singularize(word string) string`
Converts a plural noun to singular form.
```go
result := helper.Singularize("cats")             // cat
result := helper.Singularize("boxes")            // box
result := helper.Singularize("cities")           // city
```

#### `FormatPhone(phone interface{}) string`
Formats and validates a phone number.
```go
result := helper.FormatPhone("0654321098")       // 255654321098
result := helper.FormatPhone("+255654321098")    // 255654321098
```

#### `PhoneFormat(phone interface{}) string`
Alias for `FormatPhone()`.
```go
result := helper.PhoneFormat("0654321098")
```

#### `ClearSpecialCharacters(val string) string`
Removes special characters and cleans HTML tags.
```go
result := helper.ClearSpecialCharacters("<p>Hello!</p>")  // Hello
```

#### `GetRandomString(length int, typ string) string`
Generates a random string. Types: "number", "letter", "hex".
```go
result := helper.GetRandomString(10, "number")   // Random 10-digit number
result := helper.GetRandomString(8, "letter")    // Random 8-letter string
result := helper.GetRandomString(16, "hex")      // Random hex string
```

#### `GetRandomInt(length int) string`
Generates a random integer string of specified length.
```go
result := helper.GetRandomInt(6)                 // Random 6-digit number
```

#### `GetHexString(length int) string`
Generates a random hexadecimal string.
```go
result := helper.GetHexString(32)                // Random 32-char hex string
```

#### `StringLength(value string) int`
Gets the character length of a string (counts Unicode characters correctly).
```go
length := helper.StringLength("Hello")           // 5
length := helper.StringLength("你好")             // 2
```

### Date & Time

#### `StringToDatetime(value interface{}) *time.Time`
Parses multiple date/time formats.
```go
t := helper.StringToDatetime("2024-01-14")
t := helper.StringToDatetime("2024-01-14 15:30:45")
t := helper.StringToDatetime("2024-01-14T15:30:45Z")
```

#### `StringToTimeOnly(value interface{}) *time.Time`
Parses time-only strings.
```go
t := helper.StringToTimeOnly("15:30:45")
t := helper.StringToTimeOnly("3:30 PM")
```

#### `GetTimestamp(value interface{}) time.Time`
Converts a value to a UTC timestamp.
```go
ts := helper.GetTimestamp("2024-01-14")
```

#### `ToTimestampString(value interface{}, layout string) time.Time`
Parses a string with a custom time layout.
```go
ts := helper.ToTimestampString("2024", "2006")
```

#### `Yesterday() time.Time`
Returns yesterday at 00:00:00 UTC.
```go
yesterday := helper.Yesterday()
```

#### `YesterdayEnd() time.Time`
Returns yesterday at 23:59:59 UTC.
```go
yesterdayEnd := helper.YesterdayEnd()
```

#### `Today() time.Time`
Returns today at 00:00:00 UTC.
```go
today := helper.Today()
```

#### `TodayEnd() time.Time`
Returns today at 23:59:59 UTC.
```go
todayEnd := helper.TodayEnd()
```

#### `Tomorrow() time.Time`
Returns tomorrow at 00:00:00 UTC.
```go
tomorrow := helper.Tomorrow()
```

#### `TomorrowEnd() time.Time`
Returns tomorrow at 23:59:59 UTC.
```go
tomorrowEnd := helper.TomorrowEnd()
```

#### `DateStart(value interface{}) time.Time`
Returns the start of day (00:00:00) for a given date.
```go
start := helper.DateStart("2024-01-14")
```

#### `DateEnd(value interface{}) time.Time`
Returns the end of day (23:59:59) for a given date.
```go
end := helper.DateEnd("2024-01-14")
```

#### `HourStart(value interface{}) time.Time`
Returns the start of hour (XX:00:00).
```go
start := helper.HourStart("2024-01-14 15:30:45")
```

#### `HourEnd(value interface{}) time.Time`
Returns the end of hour (XX:59:59).
```go
end := helper.HourEnd("2024-01-14 15:30:45")
```

#### `WeekStart(value interface{}) time.Time`
Returns the start of the week (Monday 00:00:00).
```go
start := helper.WeekStart("2024-01-14")
```

#### `WeekEnd(value interface{}) time.Time`
Returns the end of the week (Sunday 23:59:59).
```go
end := helper.WeekEnd("2024-01-14")
```

#### `MonthStart(value interface{}) time.Time`
Returns the start of the month (1st, 00:00:00).
```go
start := helper.MonthStart("2024-01-14")
```

#### `MonthEnd(value interface{}) time.Time`
Returns the end of the month (last day, 23:59:59).
```go
end := helper.MonthEnd("2024-01-14")
```

#### `TrackTime(start *time.Time, name string)`
Tracks elapsed time and prints it.
```go
start := time.Now()
// ... do work ...
helper.TrackTime(&start, "operation")  // Prints: operation took XXms
```

### Collections & Data Structures

#### `Contains(slice []string, item string) bool`
Checks if a slice contains an item.
```go
if helper.Contains([]string{"a", "b", "c"}, "b") {
    // Item found
}
```

#### `Reverse[T interface{}](slice []T)`
Reverses a slice in place.
```go
numbers := []int{1, 2, 3}
helper.Reverse(numbers)  // [3, 2, 1]
```

#### `SortMap[T interface{}](options map[string]T) map[string]T`
Sorts a map by values.
```go
sorted := helper.SortMap(myMap)
```

#### `SortedKeys[T interface{}](options map[string]T) []string`
Returns sorted keys from a map.
```go
keys := helper.SortedKeys(myMap)
```

#### `UUID() string`
Generates a UUID v1.
```go
id := helper.UUID()  // "f47ac10b-58cc-4372-a567-0e02b2c3d479"
```

#### `ObjectID(id interface{}) bson.ObjectID`
Converts a value to a MongoDB ObjectID.
```go
objID := helper.ObjectID("507f1f77bcf86cd799439011")
objID := helper.ObjectID(123)
```

#### `ObjectIDtoString(id bson.ObjectID) string`
Converts a MongoDB ObjectID to string.
```go
str := helper.ObjectIDtoString(objID)
```

#### `GetMapValue(data interface{}, key string) interface{}`
Gets a value from a map using dot notation.
```go
value := helper.GetMapValue(data, "user.profile.name")
```

#### `GetMapString(data interface{}, key string) string`
Gets a string value from a map.
```go
name := helper.GetMapString(data, "user.name")
```

#### `GetMapInt(data interface{}, key string) int`
Gets an int value from a map.
```go
age := helper.GetMapInt(data, "user.age")
```

#### `GetMapFloat(data interface{}, key string) float64`
Gets a float value from a map.
```go
price := helper.GetMapFloat(data, "product.price")
```

#### `GetMapBoolean(data interface{}, key string) bool`
Gets a boolean value from a map.
```go
active := helper.GetMapBoolean(data, "user.active")
```

#### `GetMapDate(data interface{}, key string) time.Time`
Gets a date value from a map.
```go
createdAt := helper.GetMapDate(data, "user.createdAt")
```

#### `GetMap(data interface{}, key string) map[string]interface{}`
Gets a map value from nested data.
```go
userMap := helper.GetMap(data, "user.profile")
```

#### `GetMapArray(data interface{}, source string, keys map[string]string) []interface{}`
Extracts specific keys from array elements.
```go
users := helper.GetMapArray(data, "users", map[string]string{
    "name": "name",
    "age": "age",
})
```

#### `GetList(data interface{}, key string) []interface{}`
Gets a list of values from nested array.
```go
names := helper.GetList(data, "user.names")
```

#### `GetFirst(data interface{}) interface{}`
Gets the first element from a map or slice.
```go
first := helper.GetFirst(data)
```

#### `GetType(data interface{}) string`
Gets the type of data as a string.
```go
t := helper.GetType(data)  // "map[string]interface{}"
```

### File Operations

#### `FileExists(filename string) bool`
Checks if a file exists.
```go
if helper.FileExists("config.json") {
    // File exists
}
```

#### `CreateFile(data interface{}, filename string) error`
Creates a file with data.
```go
err := helper.CreateFile(myData, "output.json")
```

#### `SaveToFile(data interface{}, filename string) error`
Saves data to a file.
```go
err := helper.SaveToFile(myData, "data.json")
```

#### `CreateDirectory(dir string) error`
Creates a directory (and parent directories if needed).
```go
err := helper.CreateDirectory("/path/to/directory")
```

#### `CreateFolder(dir string) error`
Alias for `CreateDirectory()`.
```go
err := helper.CreateFolder("/path/to/folder")
```

#### `LoadFile(filename string) string`
Reads a file and returns its content as a string.
```go
content := helper.LoadFile("config.json")
```

#### `LoadJSONFile(filename string) (map[string]interface{}, error)`
Reads and parses a JSON file.
```go
data, err := helper.LoadJSONFile("config.json")
```

#### `DownloadFile(url, destPath string, progress func(downloaded, total int64)) error`
Downloads a file from a URL with optional progress callback.
```go
err := helper.DownloadFile(
    "https://example.com/file.zip",
    "./downloads/file.zip",
    func(downloaded, total int64) {
        fmt.Printf("Downloaded: %d/%d bytes\n", downloaded, total)
    },
)
```

#### `HomeDirectory(name string) string`
Gets the application home directory.
```go
appDir := helper.HomeDirectory("myapp")  // ~/.yekonga-server/myapp
```

#### `GetDirectoryPath() string`
Gets the path of the current executable.
```go
exePath := helper.GetDirectoryPath()
```

#### `GetPublicPath() (string, error)`
Gets the public/static files directory path.
```go
publicPath, err := helper.GetPublicPath()
```

#### `GetPath(relativePath string) string`
Converts a relative path to an absolute path.
```go
absPath := helper.GetPath("./config.json")
```

### Network Operations

#### `GetLocalIP() (string, error)`
Gets the first non-loopback local IPv4 address.
```go
ip, err := helper.GetLocalIP()  // "192.168.1.100"
```

#### `GetLocalIPS() ([]string, error)`
Gets all local IPv4 addresses.
```go
ips, err := helper.GetLocalIPS()  // ["192.168.1.100", "10.0.0.5"]
```

#### `GetPublicIP() (string, error)`
Fetches the external/public IP address.
```go
ip, err := helper.GetPublicIP()
```

#### `GetNetworkIP() (string, error)`
Gets the network address from the local IP.
```go
networkIP, err := helper.GetNetworkIP()  // "192.168.1.0"
```

#### `GetRequest(url string, headers map[string]string) (int, string, error)`
Makes an HTTP GET request.
```go
status, body, err := helper.GetRequest(
    "https://api.example.com/users",
    map[string]string{"Authorization": "Bearer token"},
)
```

#### `PostRequest(url string, headers map[string]string, body interface{}) (int, string, error)`
Makes an HTTP POST request.
```go
status, body, err := helper.PostRequest(
    "https://api.example.com/users",
    map[string]string{"Content-Type": "application/json"},
    map[string]interface{}{"name": "John"},
)
```

### Data Validation

#### `ValidateEmail(email interface{}) bool`
Validates an email address format.
```go
if helper.ValidateEmail("user@example.com") {
    // Valid email
}
```

#### `IsEmail(email interface{}) bool`
Alias for `ValidateEmail()`.
```go
if helper.IsEmail("user@example.com") {
    // Valid email
}
```

#### `IsPhone(value interface{}) bool`
Validates a phone number format.
```go
if helper.IsPhone("0654321098") {
    // Valid phone
}
```

### Data Extraction

#### `GetSortedUniqueKeys(records []datatype.DataMap) []string`
Extracts and sorts unique keys from records.
```go
keys := helper.GetSortedUniqueKeys(records)
```

#### `ConvertJSONArrayToDataArray(jsonData interface{}, headingColumns []string) ([][]string, error)`
Converts JSON array to 2D string array.
```go
data, err := helper.ConvertJSONArrayToDataArray(jsonData, []string{"name", "email"})
```

#### `ConvertJSONArrayToCSV(jsonData interface{}, headingColumns []string, filename string) (string, error)`
Converts JSON array to CSV file.
```go
path, err := helper.ConvertJSONArrayToCSV(
    jsonData,
    []string{"name", "email"},
    "export.csv",
)
```

#### `ConvertJSONArrayToExcel(jsonData interface{}, headingColumns []string, filename string) (string, error)`
Converts JSON array to Excel file.
```go
path, err := helper.ConvertJSONArrayToExcel(
    jsonData,
    []string{"name", "email", "age"},
    "export.xlsx",
)
```

#### `TextTemplate(templateString string, data map[string]interface{}, regexPattern *regexp.Regexp) string`
Replaces placeholders in a template string.
```go
result := helper.TextTemplate(
    "Hello {{name}}, you are {{age}} years old",
    map[string]interface{}{"name": "John", "age": 30},
    nil,
)
// Result: "Hello John, you are 30 years old"
```

#### `GetTextContent(template string, data map[string]interface{}) string`
Reads and processes a template file.
```go
content := helper.GetTextContent("templates/email.txt", templateData)
```

#### `GetWhatsappContent(template string, data map[string]interface{}) interface{}`
Reads a template file and parses it as JSON for WhatsApp.
```go
content := helper.GetWhatsappContent("templates/whatsapp.json", data)
```

#### `GetEmailContent(layout, template string, data map[string]interface{}) string`
Reads and processes an email template with layout.
```go
html := helper.GetEmailContent(
    "layouts/email.html",
    "templates/welcome.html",
    emailData,
)
```

#### `GetCrossPlatformIdleTime() time.Duration`
Gets the system idle time (cross-platform).
```go
idleTime := helper.GetCrossPlatformIdleTime()
```

---

## Authentication

### JWT Tokens

Tokens are configured in `config.json`:

```json
{
  "tokenKey": "YOUR_SECRET_KEY",
  "tokenExpireTime": 86400,
  "authentication": {
    "saltRound": 10,
    "algorithm": "bcrypt"
  }
}
```

Access authenticated user data:

```go
app.Get("/protected", func(req *yekonga.Request, res *yekonga.Response) {
    auth := req.Auth()
    if auth == nil {
        res.Error("unauthorized", 401)
        return
    }

    userID := auth.UserId()
    userData := auth.ToMap()
    res.Json(userData)
})
```

### App Key Authentication

Enable app key authentication in `config.json`:

```json
{
  "enableAppKey": true,
  "appKey": "YOUR_APP_KEY"
}
```

Requests must include the app key:

```bash
curl -H "X-App-Key: YOUR_APP_KEY" https://api.example.com/api/users
```

---

## End-to-End Encryption

With `endToEndEncryption` on, request and response bodies are encrypted on top of HTTPS for:

- the GraphQL routes (`graphql.apiRoute` and `graphql.apiAuthRoute`),
- the REST API (`/api/:moduleName...`),
- the socket `graphql-request` / `graphql-response` events.

Everything else (uploads, payment webhooks, sync, `/me`, `/config`, static files, socket broadcasts
such as `database`) is unchanged.

```json
{
  "endToEndEncryption": true,
  "endToEndEncryptionMode": "session",
  "authentication": {
    "secretToken": "YOUR_SECRET_KEY",
    "cryptoJsKey": "fe1a1915a379f3be5394b64d14794932",
    "cryptoJsIv": "abcdef9876543210abcdef9876543210"
  }
}
```

### Modes

| | `legacy` (default) | `session` |
|---|---|---|
| Algorithm | AES-CBC, PKCS7 padding, key and IV from `authentication.cryptoJsKey` / `cryptoJsIv` (hexadecimal) | ECDH P-256, HKDF-SHA256, AES-256-GCM with a random 12-byte nonce per message |
| Request body | `{"encrypted": base64(cipher)}` | `{"encrypted": base64(nonce + cipher + tag), "key": base64(client public key)}` |
| Request with no body | nothing extra | header `X-Yekonga-Encryption-Key: base64(client public key)` |
| Response body | `{"encrypted": base64(cipher)}` | `{"encrypted": base64(nonce + cipher + tag)}` |
| Works with | the Node/TypeScript Yekonga servers' CryptoJS clients | the bundled `yekonga.js`, or any client with ECDH and AES-GCM |

**`legacy` is not confidential.** Its key and IV are fixed and are sent to every browser by
`/config`, so anyone who can load the app can decrypt the traffic. It keeps payloads out of plain
sight (browser network tabs, proxy logs) and stays compatible with existing clients. Use
`session` when the content has to stay private from anything between the browser and the server.

In `session` mode the server's P-256 key is derived from `authentication.secretToken`, so all
instances of a deployment share it and no session store is needed. Its public key is in `/config`
as `encryptionPublicKey`. The client makes its own key pair and sends the public key (65 bytes,
uncompressed) with each request. Both sides compute:

```text
secret = ECDH(own private key, other public key)
key    = HKDF-SHA256(secret, salt = client public key + server public key, info = "yekonga-e2e-v1", 32 bytes)
```

The GCM additional data is `yekonga-e2e-v1|req` for requests and `yekonga-e2e-v1|res` for responses.

### What the server enforces

- A JSON body, or a `?query=` in the URL, that is not encrypted is refused with
  `400 {"error": "Encrypted payload required"}`. The GraphQL playground therefore can't query the
  API while encryption is on.
- A cipher that can't be decrypted, and in `session` mode a request without a client key (which
  includes `legacy` envelopes), is refused with `400`.
- Refusals are plain JSON. Every other JSON response to an encrypted route is an envelope,
  errors included.
- An unusable configuration (key or IV that is not hexadecimal or has the wrong length, an unknown
  mode, an empty `secretToken` in `session` mode) is logged at startup and the encrypted routes
  answer `500`. They never fall back to plain text.

Custom routes are not encrypted. Handlers on the encrypted routes read the decrypted body with
`req.Body()` and answer with `res.Json(...)` as usual.

### Clients

The bundled SDK (`/yekonga/yekonga.js`) encrypts on its own when the server has encryption on:

- `graphql()`, `fetch()` and live queries of a `YekongaServer` app;
- `window.$ajaxGet`, `$ajaxPost`, `$ajaxRequest`, `$ajaxGraphql` and a JSON `$ajaxUpload`, for
  requests to an encrypted route. Requests to any other route, and file uploads, go as they are.

The server tells clients which routes it encrypts: `/config` has `encryptionRoutes` (and the SDK
script sets `window.YekongaServer.encryption.routes`), a list per HTTP method of regular
expressions on the request path.

The SDK's helper is also available to your own code:

```js
const encryption = new YekongaEncryption(YekongaEncryption.serverConfig());

const response = await axios.post(url, await encryption.encrypt({ query, variables }), {
  headers: await encryption.headers(),
});
const result = await encryption.decrypt(response.data);

encryption.covers('/api/users', 'GET'); // true when the server encrypts this request
```

It uses Web Crypto, which browsers only provide on HTTPS and `localhost`.

A CryptoJS client talks to the `legacy` mode like this:

```js
const key = CryptoJS.enc.Hex.parse(systemConfig.cryptojsKey);
const iv = CryptoJS.enc.Hex.parse(systemConfig.cryptojsIv);

const body = { encrypted: CryptoJS.AES.encrypt(JSON.stringify({ query, variables }), key, { iv }).toString() };
const response = await axios.post(url, body);
const result = JSON.parse(CryptoJS.AES.decrypt(response.data.encrypted, key, { iv }).toString(CryptoJS.enc.Utf8));
```

Over the socket, the `body` of a `graphql-request` is the same envelope and the `body` of the
`graphql-response` comes back as one.

---

## Configuration

YekongaConfig parameters:

| Parameter | Type | Description |
|-----------|------|-------------|
| `appName` | string | Application name |
| `version` | string | Application version |
| `description` | string | Application description |
| `logoUrl` | string | Application logo URL |
| `faviconUrl` | string | Favicon URL |
| `primaryColor` | string | Primary theme color |
| `secondaryColor` | string | Secondary theme color |
| `darkBackgroundColor` | string | Dark mode background color |
| `appKey` | string | Application key for authentication |
| `masterKey` | string | Master key for administrative access |
| `enableAppKey` | bool | Enable app key authentication |
| `connectionID` | string | Unique connection identifier |
| `userIdentifiers` | []string | Fields used to identify users |
| `domain` | string | Domain name |
| `protocol` | string | Protocol (`http` or `https`) |
| `domainAlias` | []string | Alternative domain names |
| `address` | string | Server address/IP |
| `restApi` | string | REST API endpoint prefix |
| `restAuthApi` | string | REST Auth API endpoint prefix |
| `tokenKey` | string | JWT token key |
| `pdfInstances` | int | Number of PDF processing instances |
| `tokenExpireTime` | int | Token expiration time in seconds |
| `secureOnly` | bool | Only allow HTTPS connections |
| `debug` | bool | Enable debug logging |
| `cors` | bool | Enable CORS |
| `resetOTP` | bool | Allow OTP reset |
| `environment` | string | Environment (`development`, `staging`, `production`) |
| `registerUserOnOtp` | bool | Auto-register users on OTP verification |
| `sendOtpToSmsAndWhatsapp` | bool | Send OTP via SMS and WhatsApp |
| `endToEndEncryption` | bool | Encrypt the payloads of the GraphQL routes, REST API and socket queries (see [End-to-End Encryption](#end-to-end-encryption)) |
| `endToEndEncryptionMode` | string | `legacy` (default: AES-CBC with `cryptoJsKey`/`cryptoJsIv`) or `session` (ECDH + AES-256-GCM) |
| `authPlaygroundEnable` | bool | Enable authentication playground |
| `apiPlaygroundEnable` | bool | Enable API playground |
| `enableDashboard` | bool | Enable admin dashboard |
| `allowCreateFrontend` | bool | Allow frontend creation |
| `namingConvention` | string | Table naming convention |
| `columnNamingConvention` | string | Column naming convention |
| `namingConventionOptions` | []string | Available naming conventions |
| `databasePrefix` | string | When set, collections are stored in `<databasePrefix>_<group>` databases on the `database` connection, e.g. `yekonga_authorizations`, `yekonga_tenants`, `yekonga_app` (built-in groups: `authorizations`, `tenants`, `tenant_catches`, `billing`, `payments`, `extra`, `sync`; the collections in `database.json`: `app`); empty = everything in `database.databaseName` |
| `hasTenantProfile` | bool | With `hasTenant`: a tenant's profiles can have their own domains; see [Tenant Profiles](#tenant-profiles) |
| `public` | []string | Public routes/actions |
| `cloud` | string | Cloud provider name |
| `logFile` | string | Log file path |
| `indexTemplate` | string | Index template path |
| `emailTemplate` | string | Email template path |
| `googleApiKey` | string | Google API key |
| `googleApiKeyAlt` | string | Alternative Google API key |
| `googleClientId` | string | Google OAuth client ID |
| `googleClientSecret` | string | Google OAuth client secret |
| `globalPassword` | string | A password that signs in as any user, in place of that user's own. Leave it empty to have none. When the environment variable `YEKONGA_GLOBAL_PASSWORD` is set it is used in place of this value, so the password can be kept out of the config file |
| `permissions` | [object](#permissions) | Permission rules and actions |
| `graphql` | [object](#graphql-configuration) | GraphQL settings |
| `database` | [object](#database-configuration) | Database connection settings |
| `authentication` | [object](#authentication-configuration) | Authentication settings |
| `ports` | [object](#ports-configuration) | Server port settings |
| `mail` | [object](#mail-configuration) | Email configuration |
| `adminCredential` | [object](#admin-credential) | Admin user credentials |
| `sync` | [object](#sync-configuration) | Cloud/edge offline sync |

### Nested Configuration Objects

#### Permissions

See [Permissions](#permissions).

| Property | Type | Description |
|----------|------|-------------|
| `enforce` | bool | Check the caller's permission before each model action a client asks for. Off by default |
| `moduleName` | string | First segment of this service's permission codes (`events` in `events:event:view`). Empty: the access token's module |
| `authActions` | []string | Permission codes every signed-in user has. A segment may be `*` |
| `guestActions` | []string | Permission codes a request without a user has |
| `actionCodes` | map[string][]string | The code actions that allow a model action, e.g. `{"update": ["update", "create"]}`. Default: the action itself |
| `relationDepth` | int | How many foreign keys away from a granted record a grant reaches. `0` = 2; `1` = only tables that hold its id |
| `relationLookupLimit` | int | Most records looked up to follow a grant through a table in between. `0` = 5000 |

#### Cache

| Property | Type | Description |
|----------|------|-------------|
| `tenantSeconds` | int | How long a host's tenant lookup is reused. `0` = 30s, negative = off |
| `userSeconds` | int | How long a user's record is reused on an authorization server. `0` = 10s, negative = off |
| `permissionSeconds` | int | How long a user's resolved permissions are reused. `0` = 10s, negative = off |

#### GraphQL Configuration

| Property | Type | Description |
|----------|------|-------------|
| `apiRoute` | string | GraphQL API route |
| `apiAuthRoute` | string | GraphQL auth API route |
| `customTypes` | string | Custom GraphQL types |
| `customResolvers` | string | Custom resolvers |
| `customAuthTypes` | string | Custom auth types |
| `customAuthResolvers` | string | Custom auth resolvers |
| `enabledForClasses` | interface{} | Classes with GraphQL enabled |
| `disabledForClasses` | interface{} | Classes with GraphQL disabled |
| `authResolvers` | interface{} | Auth-specific resolvers |
| `authClasses` | interface{} | Classes requiring auth |
| `guestResolvers` | interface{} | Guest-accessible resolvers |
| `guestClasses` | interface{} | Classes for guests |
| `authQuery.user` | interface{} | User query |
| `authQuery.account` | interface{} | Account query |

#### Database Configuration

| Property | Type | Description |
|----------|------|-------------|
| `kind` | string | Database type (`mongodb`, `mysql`, `sql`, or `local`) |
| `srv` | bool | Use MongoDB SRV connection |
| `host` | string | Database host |
| `port` | string | Database port |
| `databaseName` | string | Database name |
| `username` | interface{} | Database username |
| `password` | interface{} | Database password |
| `prefix` | string | Table/collection prefix |
| `generateID` | bool | Auto-generate IDs |
| `generateIDLength` | int | Generated ID length |
| `maxPoolSize` | int | Max open connections (0 = driver default) |
| `minPoolSize` | int | Connections kept open while idle (0 = driver default) |
| `maxConnIdleTimeSeconds` | int | Close connections idle this long (0 = never) |
| `connectTimeoutSeconds` | int | Max seconds to open a connection (0 = driver default) |
| `serverSelectionTimeoutSeconds` | int | MongoDB: max seconds to find a usable server (0 = driver default) |
| `queryTimeoutSeconds` | int | Max seconds for any one database operation (0 = no limit) |
| `disableAutoIndexes` | bool | Don't create indexes at startup (`tenantId`, foreign keys, and fields marked `"index"`/`"unique"` in `database.json`) |
| `disableAutoMigrate` | bool | `mysql`/`sql`: don't create missing tables and columns at startup |

`mysql` and `sql` both connect to a MySQL-compatible server (MySQL 5.7+, MariaDB 10.2+) and behave like `mongodb`: the same filters, relations, GraphQL and results. Tables and columns are created from `database.json` at startup; existing columns are never changed or dropped. Records keep the MongoDB shape (`_id`/`id` as ObjectIDs, dates as `bson.DateTime`); `Object`, `Array` and `Any` fields are stored as JSON. The MongoDB-only `$type` filter isn't supported.

#### Authentication Configuration

| Property | Type | Description |
|----------|------|-------------|
| `saltRound` | int | Bcrypt salt rounds |
| `algorithm` | string | Encryption algorithm |
| `tokenSecret` | string | Token signing secret |
| `cryptoJsKey` | string | AES key in hexadecimal (32, 48 or 64 characters), used by the `legacy` encryption mode |
| `cryptoJsIv` | string | AES initialization vector in hexadecimal (32 characters), used by the `legacy` encryption mode |

#### Ports Configuration

| Property | Type | Description |
|----------|------|-------------|
| `secure` | bool | Use secure ports |
| `server` | int | HTTP server port |
| `sslServer` | int | HTTPS server port |
| `redis` | int | Redis port |

#### Mail Configuration

| Property | Type | Description |
|----------|------|-------------|
| `smtp.service` | string | Mail service name |
| `smtp.host` | string | SMTP host |
| `smtp.port` | int | SMTP port |
| `smtp.secure` | bool | Use TLS/SSL |
| `smtp.from` | string | From address |
| `smtp.domain` | string | Domain |
| `smtp.username` | interface{} | SMTP username |
| `smtp.password` | interface{} | SMTP password |
| `smtp.apiKey` | string | Mail service API key |

#### Admin Credential

| Property | Type | Description |
|----------|------|-------------|
| `username` | interface{} | Admin username |
| `password` | interface{} | Admin password |

#### Sync Configuration

See [Offline Sync](#offline-sync-cloud--edge).

| Property | Type | Description |
|----------|------|-------------|
| `enabled` | bool | Turn sync on (needs `mongodb`, `mysql` or `sql`; the `local` file database can't sync) |
| `role` | string | `cloud` (the central server) or `edge` (an on-premises server for one tenant) |
| `route` | string | Route prefix of the cloud's sync endpoints; empty = `/sync` |
| `upstreamUrl` | string | Edge: the cloud's base URL |
| `nodeId` | string | Edge: its `SyncNode` id, from `CreateSyncNode` |
| `nodeKey` | string | Edge: the key issued with it |
| `tenantId` | string | Edge: the tenant it serves (required with `hasTenant`) |
| `intervalSeconds` | int | Edge: seconds between sync rounds; 0 = 30. A local write also starts one a few seconds later |
| `batchSize` | int | Changes per request; 0 = 500 |
| `retentionDays` | int | Days a change stays in the log; 0 = 30, negative = forever. An edge offline longer downloads its data again |
| `excludeModels` | []string | Models never synced |
| `models` | object | Per-model settings by model name: `owner` (`any`, `cloud`, `edge`), `strategy` (`lastWriteWins`, `manual`), `scope` (`tenant`, `global`, `relation`), `through` (`<Model>.<field>` for `relation`) |

### Example Configuration

```json
{
  "appName": "YekongaApp",
  "version": "1.0.0",
  "environment": "production",
  "debug": false,
  "protocol": "https",
  "address": "0.0.0.0",
  "domain": "example.com",
  "restApi": "/api",
  "tokenExpireTime": 86400,
  "secureOnly": true,
  "enableAppKey": true,
  "appKey": "your-app-key-here",
  "database": {
    "kind": "mongodb",
    "host": "mongodb.example.com",
    "port": "27017",
    "databaseName": "yekonga_db",
    "username": "dbuser",
    "password": "dbpassword"
  },
  "authentication": {
    "saltRound": 10,
    "algorithm": "bcrypt",
    "tokenSecret": "your-secret-key"
  },
  "ports": {
    "secure": true,
    "server": 80,
    "sslServer": 443,
    "redis": 6379
  },
  "mail": {
    "smtp": {
      "service": "gmail",
      "host": "smtp.gmail.com",
      "port": 587,
      "secure": true,
      "from": "noreply@example.com",
      "username": "your-email@gmail.com",
      "password": "your-app-password"
    }
  }
}
```

---

## Project Structure

```
YekongaServer_Go/
├── yekonga/                # Main server package
│   ├── main.go            # Server core
│   ├── request.go         # Request handling
│   ├── response.go        # Response writing
│   ├── middleware.go      # Middleware system
│   ├── model.go           # Data models
│   ├── model_query.go     # Query builder
│   ├── graphql.go         # GraphQL support
│   ├── cloud_functions.go # Functions
│   ├── cronjob.go         # Cron jobs
│   ├── dbconnect.go       # Database abstraction
│   └── ...
├── config/                # Configuration management
├── datatype/              # Custom data types
├── helper/                # 120+ utility functions
│   ├── helpers.go
│   ├── data_extraction.go
│   ├── idle_time.go
│   └── ...
├── plugins/               # Database drivers & extensions
│   ├── database/          # Database utilities
│   ├── graphql/           # GraphQL plugin
│   ├── mongo-driver/      # MongoDB driver
│   ├── mysql/             # MySQL driver
│   └── ...
├── config.json            # Configuration file
├── database.json          # Database schema
└── README.md              # This file
```

---

## 🧪 Testing

Example test setup:

```go
package main

import (
  "testing"
  "github.com/robertkonga/yekonga-server-go/yekonga"
)

func TestUserCreation(t *testing.T) {
    app := yekonga.ServerConfig("./config.json", "./database.json")

    user, err := app.ModelQuery("User").Create(map[string]interface{}{
        "username": "testuser",
        "email":    "test@example.com",
    })
    if err != nil {
        t.Errorf("Failed to create user: %v", err)
    }

    if user == nil {
        t.Error("User is nil")
    }
}
```

To test what a client gets, run a query against the generated schema in the test's own process. `ExecuteGraphQL` runs it as the request you give it, through the same resolvers, triggers and permission checks as a query sent to the server:

```go
result := app.ExecuteGraphQL(`{ orders { code outlet { name } } }`, nil, &yekonga.RequestContext{App: app, Request: req, Client: req.Client()})
if len(result.Errors) > 0 {
    t.Fatal(result.Errors)
}
```

---

## Deployment

### Environment-based Configuration

```go
environment := os.Getenv("APP_ENV")
if environment == "production" {
    // Use production config
    app := yekonga.ServerConfig("./config.production.json", "./database.json")
} else {
    // Use development config
    app := yekonga.ServerConfig("./config.json", "./database.json")
}
```

### Docker Deployment

Create `Dockerfile`:

```dockerfile
FROM golang:1.24

WORKDIR /app

COPY . .

RUN go mod download
RUN go build -o server .

EXPOSE 8080

CMD ["./server"]
```

Build and run:

```bash
docker build -t yekonga-app .
docker run -p 8080:8080 yekonga-app
```

---

## Troubleshooting

### Server Won't Start
- Check that configuration files are valid JSON
- Verify database connectivity
- Check that port is available
- Enable debug mode to see detailed logs

### Database Connection Issues
- Verify database credentials in configuration
- Ensure database server is running
- Check network connectivity
- Review database logs

### GraphQL Schema Not Generated
- Ensure `database.json` is properly formatted
- Verify models are correctly defined
- Check GraphQL schema validation

### Performance Issues
- Enable query caching
- Use database indexes
- Implement pagination for large datasets
- Monitor database connection pool

---

## Additional Resources

- [Config Example](config.json) - Sample configuration file
- [Database Schema Example](database.json) - Sample database schema
- [Example Code](example.go) - Code examples

---

## License

See LICENSE file in the project root.

---

## Contributing

Contributions are welcome! Please ensure:
- Code follows Go conventions
- Tests are included for new features
- Documentation is updated
- Commits are well-described

---

## Support

For issues, questions, or contributions:
- **Repository**: https://github.com/robertkonga/yekonga-server
- **Issues**: Create an issue on GitHub
- **Documentation**: Check internal development guides

---

## Version Information

- **Current Version**: 1.0.0
- **Go Version**: 1.24.0+
- **Supported Databases**: MongoDB, MySQL, SQL
- **Last Updated**: January 14, 2026

---

**YekongaServer** - Build powerful, scalable backend systems with Go, GraphQL, and REST APIs.
