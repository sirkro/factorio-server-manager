package api

import (
	"path/filepath"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"os"

	"github.com/OpenFactorioServerManager/factorio-server-manager/bootstrap"
	"github.com/glebarez/sqlite"
	"github.com/gorilla/sessions"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type User bootstrap.User

type Auth struct {
	db *gorm.DB
}

var (
	sessionStore *sessions.CookieStore
	auth         Auth
	// Name of the session cookie. Cookies are shared between ports on the
	// same host, so non-default ports get their own name.
	sessionCookieName = "authentication"
)

func SetupAuth() {
	var err error

	config := bootstrap.GetConfig()

	if config.ServerPort != "" && config.ServerPort != "80" {
		sessionCookieName = "authentication-" + config.ServerPort
	}

	cookieEncryptionKey, err := base64.StdEncoding.DecodeString(config.CookieEncryptionKey)
	if err != nil {
		log.Printf("Error decoding base64 cookie encryption key: %s", err)
		panic(err)
	}
	sessionStore = sessions.NewCookieStore(cookieEncryptionKey)
	sessionStore.Options = &sessions.Options{
		Path:     "/",
		Secure:   config.Secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}

	setupCfAccess(config)

	auth.db, err = gorm.Open(sqlite.Open(config.SQLiteDatabaseFile), &gorm.Config{Logger: newDBLogger()})
	if err != nil {
		log.Printf("Error opening sqlite or gorm database: %s", err)
		panic(err)
	}

	err = auth.db.AutoMigrate(&User{})
	if err != nil {
		log.Printf("Error AutoMigrating gorm database: %s", err)
		panic(err)
	}

	var userCount int64
	auth.db.Model(&User{}).Count(&userCount)

	if userCount == 0 {
		// no user created yet, create a default one
		var password = bootstrap.GenerateRandomPassword()

		var user User
		user.Username = "admin"
		user.Password = password
		user.Role = "admin"

		err := auth.addUser(user)
		if err != nil {
			log.Printf("Error adding admin user to db: %s", err)
			panic(err)
		}

		log.Println("Created default admin user. Please change it's password as soon as possible.")
		log.Printf("Username: %s", user.Username)
		if err := saveInitialPassword(password); err != nil {
			// the only other way to hand it over
			log.Printf("Cannot save initial admin password: %v", err)
			fmt.Fprintf(os.Stderr, "[FSM] Default admin password: %s\n", password)
		} else {
			log.Printf("The password is in %s", initialPasswordFile())
		}
	}
}

// initialPasswordFile holds the generated admin password until it is changed.
// It is kept out of the log, because logs are often collected elsewhere.
func initialPasswordFile() string {
	return filepath.Join(bootstrap.GetConfig().FsmDataDir, "admin-credentials.txt")
}

func saveInitialPassword(password string) error {
	if err := os.MkdirAll(filepath.Dir(initialPasswordFile()), 0755); err != nil {
		return err
	}
	return os.WriteFile(initialPasswordFile(), []byte(password+"\n"), 0600)
}

func (a *Auth) checkPassword(username, password string) error {
	var user User
	result := a.db.Where(&User{Username: username}).Take(&user)
	if result.Error != nil {
		log.Printf("Error reading user from database: %s", result.Error)
		return result.Error
	}

	decodedHashPw, err := base64.StdEncoding.DecodeString(user.Password)
	if err != nil {
		log.Printf("Error decoding base64 password: %s", err)
		return err
	}

	err = bcrypt.CompareHashAndPassword(decodedHashPw, []byte(password))
	if err != nil {
		if err != bcrypt.ErrMismatchedHashAndPassword {
			log.Printf("Unexpected error comparing hash and pw: %s", err)
		}
		return err
	}

	// Password correct
	return nil
}

func (a *Auth) deleteUser(username string) error {
	adminUsers := []User{}
	adminQuery := a.db.Find(&User{}).Where(&User{Role: "admin"}).Find(&adminUsers)
	if adminQuery.Error != nil {
		log.Printf("Error retrieving admin user list from database: %s", adminQuery.Error)
		return adminQuery.Error
	}

	for _, user := range adminUsers {
		if user.Username == username {
			if adminQuery.RowsAffected == 1 {
				return errors.New("cannot delete single admin user")
			}
		}
	}

	result := a.db.Model(&User{}).Where(&User{Username: username}).Delete(&User{})
	if result.Error != nil {
		log.Printf("Error deleting user from database: %s", result.Error)
		return result.Error
	}
	return nil
}

func (a *Auth) hasUser(username string) (bool, error) {
	var count int64
	result := a.db.Model(&User{}).Where(&User{Username: username}).Count(&count)
	if result.Error != nil {
		log.Printf("Error checking if user exists in database: %s", result.Error)
		return false, result.Error
	}
	return count == 1, nil
}

func (a *Auth) getUser(username string) (User, error) {
	var user User
	result := a.db.Model(&User{}).Where(&User{Username: username}).Take(&user)
	if result.Error != nil {
		log.Printf("Error reading user from database: %s", result.Error)
		return User{}, result.Error
	}

	return user, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// usernameByEmail returns "" when no user has the email.
func (a *Auth) usernameByEmail(email string) (string, error) {
	email = normalizeEmail(email)
	if email == "" {
		return "", nil
	}
	var users []User
	result := a.db.Where("LOWER(TRIM(email)) = ?", email).Order("id").Limit(1).Find(&users)
	if result.Error != nil {
		log.Printf("Error reading user from database: %s", result.Error)
		return "", result.Error
	}
	if len(users) == 0 {
		return "", nil
	}
	return users[0].Username, nil
}

func (a *Auth) hasAnyEmail() (bool, error) {
	var count int64
	result := a.db.Model(&User{}).Where("TRIM(email) <> ''").Count(&count)
	if result.Error != nil {
		log.Printf("Error counting users with email: %s", result.Error)
		return false, result.Error
	}
	return count > 0, nil
}

// checkEmailFree makes sure an email belongs to one user only.
func (a *Auth) checkEmailFree(email, username string) error {
	owner, err := a.usernameByEmail(email)
	if err != nil {
		return err
	}
	if owner != "" && owner != username {
		return fmt.Errorf("email is already used by user %s", owner)
	}
	return nil
}

func (a *Auth) changeEmail(username, email string) error {
	if err := a.checkEmailFree(email, username); err != nil {
		return err
	}
	result := a.db.Model(&User{}).Where(&User{Username: username}).Update("email", normalizeEmail(email))
	if result.Error != nil {
		log.Printf("Error updating email in database: %s", result.Error)
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("user %s does not exist", username)
	}
	return nil
}

func (a *Auth) listUsers() ([]User, error) {
	var users []User
	result := a.db.Find(&users)
	if result.Error != nil {
		log.Printf("Error listing all users in database: %s", result.Error)
		return nil, result.Error
	}
	return users, nil
}

func (a *Auth) addUser(user User) error {
	if err := a.checkEmailFree(user.Email, user.Username); err != nil {
		return err
	}
	user.Email = normalizeEmail(user.Email)

	// encrypt password
	pwHash, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Error generating bcrypt hash from password: %s", err)
		return err
	}

	user.Password = base64.StdEncoding.EncodeToString(pwHash)

	// add user to db
	result := a.db.Create(&user)
	if result.Error != nil {
		log.Printf("Error creating user in database: %s", result.Error)
		return result.Error
	}

	return nil
}

func (a *Auth) addUserWithHash(user User) error {
	// add user to db
	result := a.db.Create(&user)
	if result.Error != nil {
		log.Printf("Error creating user in database: %s", result.Error)
		return result.Error
	}

	return nil
}

func (a *Auth) changePassword(username, password string) error {
	var user User
	result := a.db.Model(&User{}).Where(&User{Username: username}).Take(&user)
	if result.Error != nil {
		log.Printf("Error reading user from database: %s", result.Error)
		return result.Error
	}

	hashPW, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Error generatig bcrypt hash from new password: %s", err)
		return err
	}

	user.Password = base64.StdEncoding.EncodeToString(hashPW)

	result = a.db.Save(&user)
	if result.Error != nil {
		log.Printf("Error resaving user in database: %s", result.Error)
		return result.Error
	}

	if username == "admin" {
		if err := os.Remove(initialPasswordFile()); err != nil && !os.IsNotExist(err) {
			log.Printf("Cannot remove the initial admin password: %v", err)
		}
	}

	return nil
}

// middleware function, that will be called for every request, that has to be authorized
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// logged in by CfAccessMiddleware
		if currentIdentity(r).username != "" {
			next.ServeHTTP(w, r)
			return
		}

		session, sessionErr := sessionStore.Get(r, sessionCookieName)
		if sessionErr != nil && session != nil {
			session.Options.MaxAge = -1
			err := session.Save(r, w)
			if err != nil {
				log.Printf("Error deleting cookie: %s", err)
			}
		}

		var username string
		if sessionErr == nil {
			username, _ = session.Values["username"].(string)
		}
		if username != "" {
			hasUser, err := auth.hasUser(username)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if hasUser {
				next.ServeHTTP(w, withIdentity(r, identity{username: username}))
				return
			}
		}

		if sessionErr != nil {
			http.Error(w, sessionErr.Error(), http.StatusUnauthorized)
			return
		}

		if username == "" {
			if r.Method == "GET" && !strings.HasPrefix(r.RequestURI, "/api/") {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			http.Error(w, "Could not read username from sessioncookie", http.StatusUnauthorized)
			return
		}

		log.Printf("Unauthenticated request %s %s %s", r.Method, r.Host, r.RequestURI)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}
