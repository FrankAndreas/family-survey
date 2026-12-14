package api

// The picture routes (port of backend/app/pictures_api.py): one's own collection, and the bytes for whoever may see a
// picture. They only translate: the rules are in package pictures, who may see a picture in package visibility.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
	"github.com/frankandreas/family-survey/backend-go/internal/pytext"
	"github.com/frankandreas/family-survey/backend-go/internal/surveys"
	"github.com/frankandreas/family-survey/backend-go/internal/visibility"
)

// cacheControl: private, as a later loss of access must not be answered from a shared cache. The bytes behind an id
// never change.
const cacheControl = "private, max-age=86400"

// maxForm bounds an upload's whole form, as nginx's client_max_body_size in front does for the Python backend (16m,
// frontend/nginx.conf): the picture's limit and a MiB for the rest of the form.
const maxForm = limits.MaxUploadBytes + 1024*1024

type pictureOut struct{ Body PictureOut }

type picturePath struct {
	PictureID string `path:"picture_id"`
}

// lastQuery is a query parameter as FastAPI reads it: the last of repeated values, and an empty value is a value; ok
// false when it is not there. (Huma takes the first, and skips empty ones.)
func lastQuery(r *http.Request, name string) (value string, ok bool) {
	values := r.URL.Query()[name]
	if len(values) == 0 {
		return "", false
	}
	return values[len(values)-1], true
}

// literalError is the 422 of a query parameter that may only be `want`, as FastAPI answers it (without the value).
func literalError(name, want string) error {
	return &apierr.Error{Status: http.StatusUnprocessableEntity, Detail: []apierr.ValidationItem{
		{Type: "literal_error", Loc: []any{"query", name}, Msg: "Input should be '" + want + "'"},
	}}
}

// literalQuery reads a query parameter that may only be `want` (Literal[want] | None): whether it was given.
func literalQuery(r *http.Request, name, want string) (bool, error) {
	value, ok := lastQuery(r, name)
	if ok && value != want {
		return false, literalError(name, want)
	}
	return ok, nil
}

func queryParam(name string, schema *huma.Schema, description string) *huma.Param {
	return &huma.Param{Name: name, In: "query", Schema: schema, Description: description}
}

// labelFrom is the file's name without folder and extension, cut to fit ("IMG_0001.HEIC" → "IMG_0001"), as
// PureWindowsPath(name).stem gives it: folders end at / and at \.
func labelFrom(fileName string) string {
	return pytext.Strip(pytext.Cut(pytext.Strip(stem(windowsName(fileName))), limits.MaxLabel))
}

// windowsName is PureWindowsPath(path).name: the last part, after a drive ("C:") or a share ("\\server\share").
func windowsName(path string) string {
	isSep := func(r rune) bool { return r == '/' || r == '\\' }
	if runes := []rune(path); len(runes) >= 2 && runes[1] == ':' {
		path = string(runes[2:])
	} else if len(runes) >= 2 && isSep(runes[0]) && isSep(runes[1]) {
		// A share: its server and name are the drive, not parts of the path
		parts := strings.FieldsFunc(path, isSep)
		if len(parts) <= 2 {
			return ""
		}
		path = strings.Join(parts[2:], "/")
	}
	parts := strings.FieldsFunc(path, isSep)
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "." {
			return parts[i]
		}
	}
	return ""
}

// stem is the name without its last extension, unless that leaves nothing but dots (".bashrc", "..").
func stem(name string) string {
	if i := strings.LastIndex(name, "."); i != -1 && strings.TrimLeft(name[:i], ".") != "" {
		return name[:i]
	}
	return name
}

// upload is what POST /api/pictures was sent.
type upload struct {
	data     []byte
	fileName string
	// label: the form's label field, also when it is empty (a pasted picture is sent with label=""); nil without one
	label *string
}

// readUpload reads the form as it streams in: of the file only one byte past the limit is kept, enough to know it is
// too big. FastAPI takes the last of repeated fields; so does this.
func readUpload(r *http.Request) (upload, error) {
	var u upload
	r.Body = http.MaxBytesReader(nil, r.Body, maxForm)
	reader, err := r.MultipartReader()
	if err != nil {
		return u, missingFile()
	}
	found := false
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return u, formError(err)
		}
		_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		fileName, isFile := params["filename"]
		switch name := params["name"]; {
		case name == "file" && isFile:
			data, err := io.ReadAll(io.LimitReader(part, limits.MaxUploadBytes+1))
			if err == nil {
				_, err = io.Copy(io.Discard, part)
			}
			if err != nil {
				return u, formError(err)
			}
			u.data, u.fileName, found = data, fileName, true
		case name == "label" && !isFile:
			value, err := io.ReadAll(part)
			if err != nil {
				return u, formError(err)
			}
			label := string(value)
			u.label = &label
		}
	}
	if !found {
		return u, missingFile()
	}
	return u, nil
}

// missingFile is FastAPI's 422 for a form without the file.
func missingFile() error {
	return &apierr.Error{Status: http.StatusUnprocessableEntity, Detail: []apierr.ValidationItem{
		{Type: "missing", Loc: []any{"body", "file"}, Msg: "Field required"},
	}}
}

// formError is a form that can't be read: past the size nginx lets through, the picture is too big; otherwise
// Starlette's 400.
func formError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return apierr.New(http.StatusRequestEntityTooLarge, "picture_too_big", map[string]any{"max": limits.MaxUploadBytes})
	}
	return apierr.New(http.StatusBadRequest, "There was an error parsing the body", nil)
}

func (s *server) pictureOut(ctx context.Context, d *surveys.DB, p pictures.Meta) (PictureOut, error) {
	uses, err := pictures.Uses(ctx, d.Queries, p.ID)
	return PictureOut{ID: p.ID, Label: p.Label, Category: p.Category, Width: int(p.Width), Height: int(p.Height), Uses: uses}, err
}

// store puts the bytes into the viewer's collection with the label (pictures.add): the label is checked first, then
// the picture is processed, outside the transaction (it takes a while, and the database has one connection).
func (s *server) store(ctx context.Context, data []byte, label string) (*pictureOut, error) {
	viewer := auth.ViewerFrom(ctx)
	label, err := pictures.CleanLabel(label)
	if err != nil {
		return nil, err
	}
	processed, err := pictures.Process(ctx, data)
	if err != nil {
		return nil, err
	}
	out := &pictureOut{}
	err = s.inTx(ctx, func(d *surveys.DB) error {
		p, err := pictures.Store(ctx, d.Queries, viewer.User, processed, label, d.UTCNow())
		if err != nil {
			return err
		}
		out.Body, err = s.pictureOut(ctx, d, p)
		return err
	})
	return out, err
}

func (s *server) registerPictures() {
	tags := []string{"pictures"}

	loggedIn(s, huma.Operation{
		OperationID: "upload", Method: http.MethodPost, Path: "/api/pictures", Tags: tags, Summary: "Upload",
		Description:   "A picture into one's collection; the same picture again answers the one already there.",
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, _ *struct{}) (*pictureOut, error) {
		u, err := readUpload(request(ctx))
		if err != nil {
			return nil, err
		}
		label := labelFrom(u.fileName)
		if u.label != nil {
			label = *u.label
		}
		return s.store(ctx, u.data, label)
	})
	// The form is read from the request itself (readUpload), as it streams in: documented only once registered, as
	// Huma would read a body it is given
	s.api.OpenAPI().Paths["/api/pictures"].Post.RequestBody = &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		"multipart/form-data": {Schema: &huma.Schema{Ref: "#/components/schemas/Body_upload_api_pictures_post"}},
	}}

	loggedIn(s, huma.Operation{
		OperationID: "from_link", Method: http.MethodPost, Path: "/api/pictures/from-link", Tags: tags,
		Summary: "From Link", DefaultStatus: http.StatusCreated,
		Description: "A picture from a link (public addresses only, see linkfetch.py) into one's collection, without a label.",
	}, func(ctx context.Context, in *struct{ Body PictureFromLinkIn }) (*pictureOut, error) {
		data, err := s.FetchLink(ctx, pytext.Strip(in.Body.URL))
		if err != nil {
			return nil, err
		}
		return s.store(ctx, data, "")
	})

	loggedIn(s, huma.Operation{
		OperationID: "list_pictures", Method: http.MethodGet, Path: "/api/pictures", Tags: tags, Summary: "List Pictures",
		Description: "One's own pictures, newest first. `category`: only that one (\"\" for those without); `q`: the " +
			"label contains it, regardless of case (compared in Python: SQLite's lower() knows only ASCII).",
		Parameters: []*huma.Param{
			queryParam("category", &huma.Schema{Type: "string", Nullable: true}, ""),
			queryParam("q", &huma.Schema{Type: "string", Nullable: true}, ""),
		},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []PictureOut }, error) {
		r := request(ctx)
		var category *string
		if value, ok := lastQuery(r, "category"); ok {
			category = &value
		}
		query, _ := lastQuery(r, "q")
		out := &struct{ Body []PictureOut }{Body: []PictureOut{}}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			found, err := pictures.List(ctx, d.Queries, auth.ViewerFrom(ctx).ID, category, query)
			for _, p := range found {
				out.Body = append(out.Body, PictureOut{
					ID: p.ID, Label: p.Label, Category: p.Category, Width: int(p.Width), Height: int(p.Height), Uses: p.Uses,
				})
			}
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "categories", Method: http.MethodGet, Path: "/api/pictures/categories", Tags: tags, Summary: "Categories",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body CategoriesOut }, error) {
		out := &struct{ Body CategoriesOut }{Body: CategoriesOut{Categories: []CategoryOut{}}}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			counts, err := d.CategoryCounts(ctx, auth.ViewerFrom(ctx).ID)
			for _, c := range counts {
				if c.Category == "" {
					out.Body.Uncategorised += int(c.Count)
					continue
				}
				out.Body.Categories = append(out.Body.Categories, CategoryOut{Name: c.Category, Count: int(c.Count)})
			}
			// Alphabetical regardless of case; the same name folded keeps the database's order (Python's stable sort)
			slices.SortStableFunc(out.Body.Categories, func(a, b CategoryOut) int {
				return cmp.Compare(pytext.Casefold(a.Name), pytext.Casefold(b.Name))
			})
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "usage", Method: http.MethodGet, Path: "/api/pictures/usage", Tags: tags, Summary: "Usage",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body PictureUsageOut }, error) {
		out := &struct{ Body PictureUsageOut }{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			usage, err := d.PictureUsage(ctx, auth.ViewerFrom(ctx).ID)
			out.Body = PictureUsageOut{Count: int(usage.Count), Bytes: int(usage.Bytes)}
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "edit", Method: http.MethodPatch, Path: "/api/pictures/{picture_id}", Tags: tags, Summary: "Edit",
	}, func(ctx context.Context, in *struct {
		PictureID string `path:"picture_id"`
		Body      PictureEditIn
	}) (*pictureOut, error) {
		viewer := auth.ViewerFrom(ctx)
		out := &pictureOut{}
		err := s.inTx(ctx, func(d *surveys.DB) error {
			p, err := pictures.Own(ctx, d.Queries, in.PictureID, viewer.User)
			if err != nil {
				return err
			}
			if in.Body.Label != nil {
				if p.Label, err = pictures.CleanLabel(*in.Body.Label); err != nil {
					return err
				}
			}
			if in.Body.Category != nil {
				if p.Category, err = pictures.NormaliseCategory(ctx, d.Queries, viewer.User, *in.Body.Category, p.ID); err != nil {
					return err
				}
			}
			if err := d.SetPicture(ctx, q.SetPictureParams{Label: p.Label, Category: p.Category, ID: p.ID}); err != nil {
				return err
			}
			out.Body, err = s.pictureOut(ctx, d, p)
			return err
		})
		return out, err
	})

	loggedIn(s, huma.Operation{
		OperationID: "delete_picture", Method: http.MethodDelete, Path: "/api/pictures/{picture_id}", Tags: tags,
		Summary: "Delete", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *picturePath) (*struct{}, error) {
		viewer := auth.ViewerFrom(ctx)
		return nil, s.inTx(ctx, func(d *surveys.DB) error {
			p, err := pictures.Own(ctx, d.Queries, in.PictureID, viewer.User)
			if err != nil {
				return err
			}
			uses, err := pictures.Uses(ctx, d.Queries, p.ID)
			if err != nil {
				return err
			}
			if uses > 0 {
				return apierr.New(http.StatusConflict, "picture_in_use", nil)
			}
			return d.DeletePicture(ctx, p.ID)
		})
	})

	loggedIn(s, huma.Operation{
		OperationID: "picture_bytes", Method: http.MethodGet, Path: "/api/pictures/{picture_id}", Tags: tags,
		Summary: "Picture Bytes",
		Description: "The picture's bytes, or its thumbnail, for whoever may see it (pictures.visible); for anyone " +
			"else 404.",
		Parameters: []*huma.Param{queryParam("size", &huma.Schema{Type: "string", Enum: []any{"thumb"}, Nullable: true}, "")},
		Responses: map[string]*huma.Response{
			"200": {Description: "The picture (WebP)", Content: map[string]*huma.MediaType{"image/webp": {}}},
		},
	}, func(ctx context.Context, in *picturePath) (*pictureBytes, error) {
		thumb, err := literalQuery(request(ctx), "size", "thumb")
		if err != nil {
			return nil, err
		}
		out := &pictureBytes{ContentType: "image/webp", CacheControl: cacheControl}
		err = s.inTx(ctx, func(d *surveys.DB) error {
			p, err := visibility.CanSeePicture(ctx, d, in.PictureID, auth.ViewerFrom(ctx))
			if err != nil {
				return err
			}
			// Only the blob that is served is read
			if thumb {
				out.Body, err = d.PictureThumb(ctx, p.ID)
			} else {
				out.Body, err = d.PictureContent(ctx, p.ID)
			}
			return err
		})
		return out, err
	})
}

type pictureBytes struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	Body         []byte
}
