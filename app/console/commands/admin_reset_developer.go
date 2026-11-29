package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	appfacades "goravel/app/facades"
	"goravel/app/models"
	"goravel/app/services"
)

// AdminResetDeveloper rotates the hidden developer admin password for one tenant
// (or the default DB when tenancy is off). The plain password is printed once.
//
//	go run . artisan admin:reset-developer --tenant=demo
//	go run . artisan admin:reset-developer --tenant=demo --password='YourStrong!Pass1'
type AdminResetDeveloper struct{}

func (r *AdminResetDeveloper) Signature() string {
	return "admin:reset-developer"
}

func (r *AdminResetDeveloper) Description() string {
	return "Reset the developer admin password (random by default; prints once; revokes tokens; clears login lockout)"
}

func (r *AdminResetDeveloper) Extend() command.Extend {
	return command.Extend{
		Category: "admin",
		Flags: []command.Flag{
			TenantScopeFlag(),
			&command.StringFlag{
				Name:    "password",
				Aliases: []string{"p"},
				Usage:   "optional explicit password (stays in shell history); omit to generate a random complex one",
			},
			&command.StringFlag{
				Name:  "username",
				Value: "developer",
				Usage: "developer username to reset; must be in ADMIN_DEVELOPER_IDS (default: developer)",
			},
		},
	}
}

func (r *AdminResetDeveloper) Handle(ctx console.Context) error {
	username := strings.TrimSpace(ctx.Option("username"))
	if username == "" {
		username = "developer"
	}
	explicit := ctx.Option("password")

	return RunTenantScopedRequire(ctx, func(tenant *models.Tenant, bound context.Context) error {
		plain, err := resetDeveloperPassword(bound, username, explicit)
		if err != nil {
			return err
		}
		label := "default"
		if tenant != nil {
			label = tenant.Code
		}
		ctx.Success(fmt.Sprintf("developer password reset for tenant=%s username=%s", label, username))
		ctx.Warning("Store this password now; it will not be shown again:")
		ctx.Line("")
		ctx.Line(plain)
		ctx.Line("")
		return nil
	})
}

func resetDeveloperPassword(bound context.Context, username, explicitPassword string) (string, error) {
	var admin models.Admin
	if err := appfacades.OrmQuery(bound).Where("username", username).First(&admin); err != nil {
		return "", fmt.Errorf("look up admin %q: %w", username, err)
	}
	if admin.ID == 0 {
		return "", fmt.Errorf("admin username %q not found", username)
	}
	svc := services.NewAdminServiceImpl(bound)
	// Only developer accounts: other admins (super admin included) are reset from the UI,
	// which keeps the forced password change.
	if !svc.IsDeveloperAdmin(admin.ID) {
		return "", fmt.Errorf("admin %q (id=%d) is not a developer admin (ADMIN_DEVELOPER_IDS)", username, admin.ID)
	}

	// An explicit password is stored exactly as typed (no trimming); blank means generate.
	plain := explicitPassword
	if strings.TrimSpace(plain) == "" {
		generated, err := services.GenerateComplexPasswordForPolicy(0, services.ResolvePasswordPolicy(bound))
		if err != nil {
			return "", err
		}
		plain = generated
	}

	// CLI operator just chose/received the password; do not force another change on login.
	// One save, so a failure never leaves a new password in the DB that was not printed.
	if err := svc.ResetPasswordWithMustChange(admin.ID, plain, false); err != nil {
		return "", err
	}
	// A reset is usually how a locked-out operator gets back in: lift login lockouts
	// from before now (later failures still lock), as platform support unlock does.
	services.NewLoginLockoutService(bound).UnlockUsername(admin.Username)
	return plain, nil
}
