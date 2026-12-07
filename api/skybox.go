package api

import (
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// max length of a single skybox texture string (modifiers included)
const skyMaxTextureLength = 256

// checks a single texture string of a skybox (i: 1-based face number for the error message)
func validateSkyTexture(i int, t string) error {
	if t == "" {
		return fmt.Errorf("texture %d is empty", i)
	}
	if len(t) > skyMaxTextureLength {
		return fmt.Errorf("texture %d is longer than %d characters", i, skyMaxTextureLength)
	}
	for _, c := range t {
		if unicode.IsControl(c) {
			return fmt.Errorf("texture %d contains control characters", i)
		}
	}
	return nil
}

// editable fields of a skybox preset
type SkyboxRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	BaseColor   string   `json:"base_color"`
	Textures    []string `json:"textures"`
}

func (req *SkyboxRequest) validate() error {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		return fmt.Errorf("name is required")
	}
	if len(req.Name) > 128 {
		return fmt.Errorf("name must be at most 128 characters")
	}
	if !viewSkyColorPattern.MatchString(req.BaseColor) {
		return fmt.Errorf("base_color has to be in the form #rrggbb")
	}
	if len(req.Textures) != 6 {
		return fmt.Errorf("a skybox needs exactly 6 textures, got %d", len(req.Textures))
	}
	for i, t := range req.Textures {
		if err := validateSkyTexture(i+1, t); err != nil {
			return err
		}
	}
	return nil
}

func (req *SkyboxRequest) apply(k *types.Skybox) {
	k.Name = req.Name
	k.Description = req.Description
	k.BaseColor = req.BaseColor
	k.Textures = req.Textures
}

// all skybox presets, ordered by name, public
func (api Api) GetSkyboxes(w http.ResponseWriter, r *http.Request) {
	list, err := api.SkyboxRepo.GetAll()
	Send(w, list, err)
}

// checks that no other preset than the one with the given uid has the name
func (api Api) checkSkyboxNameAvailable(w http.ResponseWriter, name string, uid string) bool {
	existing, err := api.SkyboxRepo.GetByName(name)
	if SendIfError(w, err) {
		return false
	}
	if existing != nil && existing.UID != uid {
		SendError(w, http.StatusConflict, fmt.Sprintf("a skybox named '%s' already exists", name))
		return false
	}
	return true
}

func decodeSkyboxRequest(w http.ResponseWriter, r *http.Request) *SkyboxRequest {
	req := &SkyboxRequest{}
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json error: %s", err.Error()))
		return nil
	}
	if err := req.validate(); err != nil {
		SendError(w, http.StatusBadRequest, err.Error())
		return nil
	}
	return req
}

// loads the preset of the uid in the url, sends a 404 if not found
func (api Api) loadSkybox(w http.ResponseWriter, r *http.Request) *types.Skybox {
	uid := mux.Vars(r)["skybox_uid"]
	if uuid.Validate(uid) != nil {
		SendError(w, http.StatusNotFound, "skybox not found")
		return nil
	}
	k, err := api.SkyboxRepo.GetByUID(uid)
	if SendIfError(w, err) {
		return nil
	}
	if k == nil {
		SendError(w, http.StatusNotFound, "skybox not found")
		return nil
	}
	return k
}

func (api Api) CreateSkybox(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionAdmin) {
		return
	}
	req := decodeSkyboxRequest(w, r)
	if req == nil {
		return
	}
	if !api.checkSkyboxNameAvailable(w, req.Name, "") {
		return
	}

	k := &types.Skybox{Created: time.Now().UnixMilli()}
	req.apply(k)
	err := api.SkyboxRepo.Create(k)
	Send(w, k, err)
}

// changes the preset, every schematic using it changes along
func (api Api) UpdateSkybox(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionAdmin) {
		return
	}
	k := api.loadSkybox(w, r)
	if k == nil {
		return
	}
	req := decodeSkyboxRequest(w, r)
	if req == nil {
		return
	}
	if !api.checkSkyboxNameAvailable(w, req.Name, k.UID) {
		return
	}

	req.apply(k)
	err := api.SkyboxRepo.Update(k)
	Send(w, k, err)
}

// removes the preset, the schematics using it go back to the regular sky
func (api Api) DeleteSkybox(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionAdmin) {
		return
	}
	k := api.loadSkybox(w, r)
	if k == nil {
		return
	}
	err := api.SkyboxRepo.Delete(k.UID)
	Send(w, true, err)
}
