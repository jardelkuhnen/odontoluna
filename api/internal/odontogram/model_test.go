package odontogram

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestValidTooth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tooth int16
		want  bool
	}{
		{11, true}, {18, true}, {21, true}, {28, true}, {31, true}, {38, true}, {41, true}, {48, true},
		{51, true}, {55, true}, {61, true}, {65, true}, {71, true}, {75, true}, {81, true}, {85, true},
		{0, false}, {10, false}, {19, false}, {20, false}, {49, false}, {56, false}, {66, false},
		{76, false}, {86, false}, {90, false}, {91, false}, {111, false}, {-11, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, ValidTooth(tt.tooth), "dente %d", tt.tooth)
	}
}

func TestChangeValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		c      Change
		fields map[string]string // nil: válido
	}{
		{"cárie na face", Change{16, SurfaceOcclusal, KindCavity, StatusPlanned}, nil},
		{"restauração existente", Change{36, SurfaceMesial, KindRestoration, StatusExisting}, nil},
		{"selante", Change{46, SurfaceBuccal, KindSealant, StatusExisting}, nil},
		{"implante do dente inteiro", Change{36, "", KindImplant, StatusExisting}, nil},
		{"bráquete", Change{11, "", KindBracket, StatusExisting}, nil},
		{"decíduo", Change{55, SurfaceLingual, KindCavity, StatusPlanned}, nil},
		{"dente inválido", Change{19, "", KindCrown, StatusExisting}, map[string]string{"tooth": "Dente inválido"}},
		{"tipo inválido", Change{11, "", "filling", StatusExisting}, map[string]string{"kind": "Tipo de marcação inválido"}},
		{"situação inválida", Change{11, "", KindCrown, "done"}, map[string]string{"status": "Situação inválida"}},
		{"situação vazia", Change{11, "", KindCrown, ""}, map[string]string{"status": "Situação inválida"}},
		{"cárie sem face", Change{11, "", KindCavity, StatusPlanned}, map[string]string{"surface": "Informe a face do dente"}},
		{"face inexistente", Change{11, "top", KindCavity, StatusPlanned}, map[string]string{"surface": "Informe a face do dente"}},
		{"coroa com face", Change{11, SurfaceMesial, KindCrown, StatusExisting}, map[string]string{"surface": "Este tipo de marcação vale para o dente inteiro"}},
		{"bráquete com face", Change{11, SurfaceMesial, KindBracket, StatusExisting}, map[string]string{"surface": "Este tipo de marcação vale para o dente inteiro"}},
		{"ausente com face", Change{11, SurfaceMesial, KindAbsent, StatusExisting}, map[string]string{"surface": "Este tipo de marcação vale para o dente inteiro"}},
		{"tudo inválido", Change{0, "x", "y", "z"}, map[string]string{"tooth": "Dente inválido", "kind": "Tipo de marcação inválido", "status": "Situação inválida"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.c.Validate()
			if tt.fields == nil {
				require.NoError(t, err)
				return
			}
			var he *httpx.Error
			require.True(t, errors.As(err, &he), "esperava *httpx.Error, veio %v", err)
			assert.Equal(t, 422, he.Status)
			assert.Equal(t, tt.fields, he.Fields)
		})
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	mk := func(surface string, k Kind, s Status) Mark {
		return Mark{Tooth: 36, Surface: surface, Kind: k, Status: s}
	}
	tests := []struct {
		name         string
		current      []Mark
		c            Change
		wantReplaced []Kind
		wantSame     bool
		wantErr      error
	}{
		{"dente limpo", nil, Change{36, SurfaceMesial, KindCavity, StatusPlanned}, nil, false, nil},
		{"mesma marcação", []Mark{mk(SurfaceMesial, KindCavity, StatusPlanned)},
			Change{36, SurfaceMesial, KindCavity, StatusExisting}, nil, true, nil},
		{"outra face do mesmo tipo", []Mark{mk(SurfaceMesial, KindCavity, StatusPlanned)},
			Change{36, SurfaceDistal, KindCavity, StatusPlanned}, nil, false, nil},
		{"mesma face, outro tipo", []Mark{mk(SurfaceMesial, KindCavity, StatusPlanned)},
			Change{36, SurfaceMesial, KindRestoration, StatusExisting}, nil, false, nil},
		{"novo estado substitui o anterior", []Mark{mk("", KindCrown, StatusExisting)},
			Change{36, "", KindImplant, StatusExisting}, []Kind{KindCrown}, false, nil},
		{"mesmo estado", []Mark{mk("", KindCrown, StatusPlanned)},
			Change{36, "", KindCrown, StatusExisting}, nil, true, nil},
		{"novo aparelho substitui o anterior", []Mark{mk("", KindBracket, StatusExisting)},
			Change{36, "", KindBand, StatusExisting}, []Kind{KindBracket}, false, nil},
		{"estado e aparelho convivem", []Mark{mk("", KindCrown, StatusExisting)},
			Change{36, "", KindBracket, StatusExisting}, nil, false, nil},
		{"face em dente ausente", []Mark{mk("", KindAbsent, StatusExisting)},
			Change{36, SurfaceMesial, KindCavity, StatusPlanned}, nil, false, ErrToothAbsent},
		{"bráquete em dente ausente", []Mark{mk("", KindAbsent, StatusExisting)},
			Change{36, "", KindBracket, StatusExisting}, nil, false, ErrToothAbsent},
		{"coroa em dente ausente troca o estado", []Mark{mk("", KindAbsent, StatusExisting)},
			Change{36, "", KindCrown, StatusExisting}, []Kind{KindAbsent}, false, nil},
		{"ausente com face", []Mark{mk(SurfaceMesial, KindRestoration, StatusExisting)},
			Change{36, "", KindAbsent, StatusExisting}, nil, false, ErrToothHasMarks},
		{"ausente com aparelho", []Mark{mk("", KindBand, StatusExisting)},
			Change{36, "", KindAbsent, StatusExisting}, nil, false, ErrToothHasMarks},
		{"ausente com coroa troca o estado", []Mark{mk("", KindCrown, StatusExisting)},
			Change{36, "", KindAbsent, StatusExisting}, []Kind{KindCrown}, false, nil},
		{"ausente de novo", []Mark{mk("", KindAbsent, StatusPlanned)},
			Change{36, "", KindAbsent, StatusExisting}, nil, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			replaced, same, err := tt.c.Resolve(tt.current)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			var kinds []Kind
			for _, m := range replaced {
				kinds = append(kinds, m.Kind)
			}
			assert.Equal(t, tt.wantReplaced, kinds)
			assert.Equal(t, tt.wantSame, same != nil)
		})
	}
}

func TestMarkPerform(t *testing.T) {
	t.Parallel()
	planned := Mark{Tooth: 16, Surface: SurfaceOcclusal, Kind: KindCavity, Status: StatusPlanned}
	c, err := planned.Perform()
	require.NoError(t, err)
	assert.Equal(t, Change{16, SurfaceOcclusal, KindCavity, StatusExisting}, c, "mesma face e tipo")

	whole := Mark{Tooth: 36, Kind: KindCrown, Status: StatusPlanned}
	c, err = whole.Perform()
	require.NoError(t, err)
	assert.Equal(t, Change{36, "", KindCrown, StatusExisting}, c)
	require.NoError(t, c.Validate())

	existing := planned
	existing.Status = StatusExisting
	_, err = existing.Perform()
	assert.ErrorIs(t, err, ErrMarkNotPlanned)
	var he *httpx.Error
	require.True(t, errors.As(err, &he))
	assert.Equal(t, 409, he.Status)
}
