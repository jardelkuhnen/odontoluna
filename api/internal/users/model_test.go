package users

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr(s string) *string { return &s }

func TestUserInputNormalize(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		in      UserInput
		want    UserInput
		wantErr bool
	}{
		"apara nome, e-mail e CRO": {
			in:   UserInput{Name: "  Ana ", Email: " ana@x.dev ", Role: auth.Dentist, CRO: ptr(" CRO-SP 123 ")},
			want: UserInput{Name: "Ana", Email: "ana@x.dev", Role: auth.Dentist, CRO: ptr("CRO-SP 123")},
		},
		"CRO em branco vira ausente": {
			in:   UserInput{Name: "Bia", Email: "bia@x.dev", Role: auth.Reception, CRO: ptr("   ")},
			want: UserInput{Name: "Bia", Email: "bia@x.dev", Role: auth.Reception},
		},
		"admin sem CRO": {
			in:   UserInput{Name: "Caio", Email: "caio@x.dev", Role: auth.Admin},
			want: UserInput{Name: "Caio", Email: "caio@x.dev", Role: auth.Admin},
		},
		"dentista sem CRO":           {in: UserInput{Name: "D", Email: "d@x.dev", Role: auth.Dentist}, wantErr: true},
		"dentista com CRO em branco": {in: UserInput{Name: "D", Email: "d@x.dev", Role: auth.Dentist, CRO: ptr(" ")}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.in.normalize()
			if tt.wantErr {
				var e *httpx.Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, 422, e.Status)
				assert.Equal(t, map[string]string{"cro": "Obrigatório para dentista"}, e.Fields)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCheckDeactivate(t *testing.T) {
	t.Parallel()
	actor := uuid.New()
	admin := User{ID: uuid.New(), Role: auth.Admin, Active: true}
	for name, tt := range map[string]struct {
		target User
		admins int
		want   error
	}{
		"a si mesmo":               {User{ID: actor, Role: auth.Admin, Active: true}, 2, ErrDeactivateSelf},
		"último admin":             {admin, 1, ErrLastAdmin},
		"sem admin ativo contado":  {admin, 0, ErrLastAdmin},
		"um de dois admins":        {admin, 2, nil},
		"dentista com um admin":    {User{ID: uuid.New(), Role: auth.Dentist, Active: true}, 1, nil},
		"admin já inativo":         {User{ID: uuid.New(), Role: auth.Admin}, 1, nil},
		"recepção com zero admins": {User{ID: uuid.New(), Role: auth.Reception, Active: true}, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkDeactivate(actor, tt.target, tt.admins))
		})
	}
}

func TestCheckRoleChange(t *testing.T) {
	t.Parallel()
	actor := uuid.New()
	admin := User{ID: uuid.New(), Role: auth.Admin, Active: true}
	for name, tt := range map[string]struct {
		target User
		role   auth.Role
		admins int
		want   error
	}{
		"admin continua admin":            {admin, auth.Admin, 1, nil},
		"a si mesmo continua admin":       {User{ID: actor, Role: auth.Admin, Active: true}, auth.Admin, 1, nil},
		"a si mesmo para dentista":        {User{ID: actor, Role: auth.Admin, Active: true}, auth.Dentist, 2, ErrDemoteSelf},
		"último admin para recepção":      {admin, auth.Reception, 1, ErrLastAdmin},
		"um de dois admins para dentista": {admin, auth.Dentist, 2, nil},
		"admin inativo para recepção":     {User{ID: uuid.New(), Role: auth.Admin}, auth.Reception, 1, nil},
		"dentista para recepção":          {User{ID: uuid.New(), Role: auth.Dentist, Active: true}, auth.Reception, 1, nil},
		"recepção para admin":             {User{ID: actor, Role: auth.Reception, Active: true}, auth.Admin, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkRoleChange(actor, tt.target, tt.role, tt.admins))
		})
	}
}
