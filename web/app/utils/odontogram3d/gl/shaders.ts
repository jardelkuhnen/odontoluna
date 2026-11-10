/**
 * Código GLSL da vista 3D. Fica em `gl/`, fora do teste de mutação: o que ele
 * desenha é conferido por E2E no navegador (ADR 0011, D3). As constantes da
 * regra de faces vêm de `faces.ts`, para o shader e o `faceAt` não divergirem.
 */
import { TABLE_CENTER, TABLE_NORMAL_Y } from '~/utils/odontogram3d/faces'

/** Número com ponto decimal, como o GLSL exige para `float`. */
const f = (n: number): string => (Number.isInteger(n) ? n.toFixed(1) : String(n))

const NORMAL_Y = f(TABLE_NORMAL_Y)
const CENTER = f(TABLE_CENTER)

export const VERT = `
attribute vec3 aPos;
attribute vec3 aNor;
uniform mat4 uViewProj;
uniform mat4 uModel;
uniform mat3 uNormalMat;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  vec4 w = uModel * vec4(aPos, 1.0);
  vWorld = w.xyz;
  vNor = uNormalMat * aNor;
  vLocal = aPos;
  vLocalNor = aNor;
  gl_Position = uViewProj * w;
}`

const PRECISION = `
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
`

/*
 * Face do dente, no referencial local:
 * 0 oclusal/incisal, 1 vestibular (+Z), 2 lingual/palatina, 3 mesial (−X), 4 distal (+X).
 * Paredes: pela direção da superfície. Mesa oclusal dos posteriores: pelas cinco zonas
 * do diagrama 2D (quadrado central e quatro trapézios), assim uma marcação mesial ou
 * distal continua visível de cima, mesmo com o dente vizinho encostado.
 * A mesma regra está em TypeScript (`faceAt`, em `faces.ts`) para os testes de unidade.
 */
const FACE_GLSL = `
uniform vec3 uCrown; /* x: altura da coroa; y: fração a partir da qual é incisal (anteriores) */
uniform vec2 uTable; /* meia-largura da mesa oclusal em X e Z (posteriores); 0 nos anteriores */
float faceOf(vec3 n, vec3 l) {
  if (uTable.x > 0.0) {
    if (n.y > ${NORMAL_Y}) {
      vec2 q = l.xz / uTable;
      if (max(abs(q.x), abs(q.y)) < ${CENTER}) return 0.0;
      if (abs(q.y) >= abs(q.x)) return q.y > 0.0 ? 1.0 : 2.0;
      return q.x < 0.0 ? 3.0 : 4.0;
    }
  } else if (n.y > ${NORMAL_Y} || l.y > uCrown.x * uCrown.y) {
    return 0.0;
  }
  if (abs(n.z) >= abs(n.x)) return n.z > 0.0 ? 1.0 : 2.0;
  return n.x < 0.0 ? 3.0 : 4.0;
}
/* Distância (aprox.) até a divisa entre faces, para desenhar o contorno da seleção. */
float faceEdge(vec3 n, vec3 l) {
  if (uTable.x > 0.0 && n.y > ${NORMAL_Y}) {
    vec2 q = abs(l.xz / uTable);
    float m = max(q.x, q.y);
    return m < ${CENTER} ? (${CENTER} - m) * 0.9 : min((m - ${CENTER}) * 0.9, abs(q.y - q.x) * 0.6);
  }
  float e = abs(abs(n.z) - abs(n.x)) * 0.7;
  if (uTable.x <= 0.0) {
    e = n.y > ${NORMAL_Y} ? abs(n.y - ${NORMAL_Y}) : min(e, abs(n.y - ${NORMAL_Y}));
    e = min(e, abs(l.y - uCrown.x * uCrown.y) * 0.25);
  }
  return e;
}`

export const FRAG_SOLID = PRECISION + FACE_GLSL + `
uniform vec3 uEye;
uniform vec3 uLight;
uniform vec3 uColor;
uniform vec3 uColor2;
uniform float uTooth;
uniform vec4 uFace[5];
uniform vec4 uTint;
uniform vec3 uRim;
uniform float uRimK;
uniform vec3 uSel;      /* x: 1 selecionado, 0.5 sob o cursor; y: face selecionada (−1: nenhuma) */
uniform vec3 uGold;
uniform vec4 uClip;
uniform float uClipOn;
uniform float uAlpha;
uniform float uSpec;
uniform float uFlat;
uniform float uPxPerMm;
uniform float uDim;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;

float pattern(float kind, float face, vec3 l, float top) {
  if (kind < 1.5) return 1.0;                               /* restauração: sólido */
  vec2 uv = (top > 0.5 || face < 0.5) ? l.xz : (face < 2.5 ? l.xy : l.zy);
  float m;
  if (kind < 2.5) {                                         /* cárie: listras a 45° */
    float s = fract((uv.x + uv.y) * 0.5);
    m = smoothstep(0.42, 0.5, s) - smoothstep(0.92, 1.0, s);
    m = 1.0 - m;
  } else {                                                  /* selante: pontos */
    vec2 g = fract(uv * 0.62) - 0.5;
    m = 1.0 - smoothstep(0.26, 0.34, length(g));
  }
  /* De longe o padrão vira ruído: cai para um meio-tom. */
  return mix(0.55, m, smoothstep(1.6, 4.0, uPxPerMm));
}

void main() {
  if (uClipOn > 0.5 && dot(vWorld, uClip.xyz) + uClip.w > 0.0) discard;
  vec3 base = uColor;
  float crown = 0.0;
  float face = -1.0;
  vec3 ln = normalize(vLocalNor);
  if (uTooth > 0.5) {
    crown = smoothstep(-0.2, 0.12, vLocal.y);
    base = mix(uColor2, uColor, crown);
    if (vLocal.y > 0.0) {
      face = faceOf(ln, vLocal);
      if (uTint.a > 0.0) {
        float margin = 1.0 - smoothstep(0.55, 0.8, vLocal.y);
        base = mix(base, uTint.rgb, max(uTint.a, margin));
      }
      for (int i = 0; i < 5; i++) {
        if (abs(face - float(i)) < 0.5 && uFace[i].a > 0.5) {
          base = mix(base, uFace[i].rgb, pattern(uFace[i].a, face, vLocal, step(${NORMAL_Y}, ln.y)));
        }
      }
    }
  }
  if (uFlat > 0.5 || !gl_FrontFacing && uClipOn > 0.5) {
    gl_FragColor = vec4(base * (uFlat > 0.5 ? 1.0 : 0.82), uAlpha);
    return;
  }
  vec3 N = normalize(vNor);
  if (!gl_FrontFacing) N = -N;
  vec3 V = normalize(uEye - vWorld);
  float diff = clamp(dot(N, uLight) * 0.5 + 0.5, 0.0, 1.0);
  diff *= diff;
  float hemi = N.y * 0.5 + 0.5;
  vec3 col = base * (0.50 + 0.16 * hemi + 0.44 * diff);
  float fres = 1.0 - max(dot(N, V), 0.0);
  float rim = fres * fres * fres;
  col = mix(col, uRim, rim * uRimK);
  col += uSpec * pow(max(dot(N, normalize(uLight + V)), 0.0), 56.0);
  if (uSel.x > 0.25) {
    col = mix(col, uGold, clamp(fres * fres * 1.5, 0.0, 1.0) * (uSel.x > 0.75 ? 0.95 : 0.5));
    if (uSel.x > 0.75 && face > -0.5) {
      float edge = faceEdge(ln, vLocal);
      float onFace = abs(face - uSel.y) < 0.5 ? 1.0 : 0.0;
      col = mix(col, uGold, (1.0 - smoothstep(0.03, 0.075, edge)) * 0.75);
      col = mix(col, uGold, onFace * 0.22);
    }
  }
  col = mix(col, vec3(dot(col, vec3(0.33))) * 0.9 + uRim * 0.1, uDim);
  gl_FragColor = vec4(col, uAlpha);
}`

export const FRAG_GHOST = PRECISION + `
uniform vec3 uEye;
uniform vec3 uColor;
uniform vec3 uGhost; /* x: opacidade de frente, y: na silhueta, z: expoente */
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  vec3 N = normalize(vNor);
  vec3 V = normalize(uEye - vWorld);
  float f = pow(1.0 - abs(dot(N, V)), uGhost.z);
  gl_FragColor = vec4(uColor, mix(uGhost.x, uGhost.y, f));
}`

export const FRAG_PICK = PRECISION + FACE_GLSL + `
uniform float uId;
uniform float uTooth;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  float face = 0.0;
  if (uTooth > 0.5 && vLocal.y > 0.0) face = faceOf(normalize(vLocalNor), vLocal) + 1.0;
  gl_FragColor = vec4(uId / 255.0, face / 255.0, 0.0, 1.0);
}`

export const VERT_CAP = `
attribute vec3 aPos;
uniform mat4 uViewProj;
varying vec3 vWorld;
void main() { vWorld = aPos; gl_Position = uViewProj * vec4(aPos, 1.0); }`

export const FRAG_CAP = PRECISION + `
uniform vec3 uColor;
uniform vec3 uColorB;
uniform float uTexture;  /* 1: osso esponjoso (trabéculas) */
uniform vec3 uAxisU;
uniform vec3 uAxisV;
uniform float uShade;
varying vec3 vWorld;
void main() {
  vec3 col = uColor;
  if (uTexture > 0.5) {
    vec2 uv = vec2(dot(vWorld, uAxisU), dot(vWorld, uAxisV)) * 0.9;
    vec2 cell = floor(uv);
    vec2 f = fract(uv) - 0.5;
    float h = fract(sin(dot(cell, vec2(127.1, 311.7))) * 43758.5453);
    vec2 o = (vec2(h, fract(h * 57.3)) - 0.5) * 0.5;
    float r = 0.18 + 0.16 * fract(h * 13.7);
    col = mix(uColorB, col, smoothstep(r - 0.06, r + 0.06, length(f - o)));
  }
  gl_FragColor = vec4(col * uShade, 1.0);
}`
