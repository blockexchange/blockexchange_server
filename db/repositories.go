package db

import (
	"database/sql"

	"cirello.io/pglock"
	"gorm.io/gorm"
)

type Repositories struct {
	AccessTokenRepo           *AccessTokenRepository
	UserRepo                  *UserRepository
	SchemaRepo                *SchemaRepository
	SchemaPartRepo            *SchemaPartRepository
	SchemaModRepo             *SchemaModRepository
	SchemaModDependencyRepo   *SchemaModDependencyRepository
	SchemaWasmStateRepo       *SchemaWasmStateRepository
	SchemaSearchRepo          *SchemaSearchRepository
	SchemaScreenshotRepo      *SchemaScreenshotRepository
	TagRepo                   *TagRepository
	CollectionRepo            *CollectionRepository
	SchemaTagRepo             *SchemaTagRepository
	SchemaStarRepo            *SchemaStarRepository
	MetaRepository            *MetaRepository
	MediaRepo                 *MediaRepository
	LuantiMediaConnectionRepo *LuantiMediaConnectionRepository
	GitMediaSourceRepo        *GitMediaSourceRepository
	SkyboxRepo                *SkyboxRepository
	PGLock                    *pglock.Client
	// schema mtime change notifications (only set up by Init, nil otherwise)
	SchemaChanges *SchemaChangeNotifier
	// irc message forwarding to the worker node (only set up by Init, nil otherwise)
	IRCRelay *IRCRelay
}

func NewRepositories(g *gorm.DB, DB *sql.DB, pgl *pglock.Client) *Repositories {
	return &Repositories{
		AccessTokenRepo:           &AccessTokenRepository{g: g},
		UserRepo:                  &UserRepository{g: g},
		SchemaRepo:                &SchemaRepository{g: g},
		SchemaPartRepo:            &SchemaPartRepository{g: g},
		SchemaModRepo:             &SchemaModRepository{g: g},
		SchemaModDependencyRepo:   &SchemaModDependencyRepository{g: g},
		SchemaWasmStateRepo:       &SchemaWasmStateRepository{g: g},
		SchemaSearchRepo:          &SchemaSearchRepository{DB: DB},
		SchemaScreenshotRepo:      &SchemaScreenshotRepository{g: g},
		TagRepo:                   &TagRepository{g: g},
		CollectionRepo:            &CollectionRepository{g: g},
		SchemaTagRepo:             &SchemaTagRepository{g: g},
		SchemaStarRepo:            &SchemaStarRepository{g: g},
		MetaRepository:            &MetaRepository{g: g},
		MediaRepo:                 &MediaRepository{g: g},
		LuantiMediaConnectionRepo: &LuantiMediaConnectionRepository{g: g},
		GitMediaSourceRepo:        &GitMediaSourceRepository{g: g},
		SkyboxRepo:                &SkyboxRepository{g: g},
		PGLock:                    pgl,
	}
}
