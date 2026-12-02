package ports

import (
	"context"

	"laguna-escondida/backend/internal/domain/dto"
)

type UserRepository interface {
	Create(ctx context.Context, user *dto.User) error
	FindByUsername(ctx context.Context, username string) (*dto.User, error)
	// FindByEmail deliberately ignores the org scope: cloud sign-in learns the organization from it.
	FindByEmail(ctx context.Context, email string) (*dto.UserInOrganization, error)
	FindByID(ctx context.Context, id string) (*dto.User, error)
	FindAll(ctx context.Context) ([]*dto.User, error)
	Update(ctx context.Context, user *dto.User) error
	UpdatePassword(ctx context.Context, id, hashedPassword string) error
	SoftDelete(ctx context.Context, id string) error
	// AnyActive reports whether the caller's organization has an active, undeleted user.
	AnyActive(ctx context.Context) (bool, error)
	// FirstAdminEmail is the email of the caller organization's earliest active admin that has one.
	FirstAdminEmail(ctx context.Context) (email string, found bool, err error)
}

type RoleRepository interface {
	FindByID(ctx context.Context, id int) (*dto.Role, error)
	FindByIDs(ctx context.Context, ids []int) ([]*dto.Role, error)
	FindByName(ctx context.Context, name string) (*dto.Role, error)
	FindAll(ctx context.Context) ([]*dto.Role, error)
}

type UserRoleRepository interface {
	Create(ctx context.Context, userRole *dto.UserRole) error
	FindByUserID(ctx context.Context, userID string) ([]*dto.UserRole, error)
	FindRolesByUserID(ctx context.Context, userID string) ([]*dto.Role, error)
	DeleteByUserID(ctx context.Context, userID string) error
	CountUsersByRoleID(ctx context.Context, roleID int) (int, error)
}
