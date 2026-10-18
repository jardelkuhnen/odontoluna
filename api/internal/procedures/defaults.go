package procedures

import (
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// Catálogo padrão de uma clínica nova (SeedDefaults). Portado do DentalPin
// (backend/app/modules/catalog/seed.py), sem IVA, com nomes em pt-BR e
// preços de referência em reais; a clínica ajusta depois. Coroas, pontes e
// pilares ficam em Prótese, como é usual no Brasil, e por isso trocam o
// prefixo REST- do DentalPin por PROT-: cada categoria tem um só prefixo.
// Preço por dente ou por face vai no nome: o catálogo guarda só o preço
// unitário.

type defaultCategory struct {
	name       string
	procedures []defaultProcedure
}

type defaultProcedure struct {
	code    string
	name    string
	price   br.Cents
	minutes int32
}

func (p defaultProcedure) data(categoryID uuid.UUID) Data {
	code := p.code
	return Data{
		CategoryID: categoryID, Code: &code, Name: p.name,
		PriceCents: p.price, DurationMinutes: p.minutes,
	}
}

// reais converte um valor inteiro em reais para centavos.
func reais(v int64) br.Cents { return br.Cents(v * 100) }

var defaultCatalog = []defaultCategory{
	{"Diagnóstico", []defaultProcedure{
		{"DX-VISIT", "Primeira consulta (exame clínico e diagnóstico)", reais(150), 30},
		{"DX-REVIEW", "Consulta de retorno", reais(100), 20},
		{"DX-RXPA", "Radiografia periapical", reais(40), 10},
		{"DX-RXPAN", "Radiografia panorâmica", reais(120), 10},
		{"DX-CBCT", "Tomografia computadorizada (cone beam)", reais(350), 20},
		{"DX-STUDY", "Documentação ortodôntica", reais(300), 45},
		{"DX-PHOTO", "Fotografias intraorais", reais(80), 15},
		{"DX-URGENT", "Consulta de urgência", reais(200), 30},
		{"DX-2ND-OPINION", "Segunda opinião", reais(150), 30},
		{"DX-TELE", "Telerradiografia lateral", reais(120), 15},
	}},
	{"Prevenção", []defaultProcedure{
		{"PREV-CLEAN", "Profilaxia (limpeza)", reais(200), 45},
		{"PREV-FLUOR", "Aplicação tópica de flúor", reais(80), 15},
		{"PREV-CHECKUP", "Consulta de manutenção preventiva", reais(120), 20},
		{"PREV-SEAL", "Selante de fóssulas e fissuras (por dente)", reais(90), 15},
		{"PREV-HYGIENE-EDU", "Orientação de higiene bucal", reais(60), 20},
		{"PREV-CLEAN-CURETTAGE", "Raspagem com curetagem", reais(350), 60},
		{"PREV-CLEAN-PED", "Profilaxia infantil", reais(150), 30},
	}},
	{"Dentística", []defaultProcedure{
		{"REST-COMP", "Restauração em resina composta (por face)", reais(200), 45},
		{"REST-AMAL", "Restauração em amálgama (por face)", reais(150), 45},
		{"REST-TEMP", "Restauração provisória", reais(100), 20},
		{"REST-INLAY-COMP", "Inlay em resina", reais(700), 60},
		{"REST-INLAY-CER", "Inlay cerâmico", reais(1300), 60},
		{"REST-OVER-COMP", "Onlay em resina", reais(850), 75},
		{"REST-OVER-CER", "Onlay cerâmico", reais(1600), 75},
		{"REST-VEN-COMP", "Faceta em resina (por dente)", reais(600), 60},
		{"REST-VEN-PORC", "Faceta em porcelana (por dente)", reais(2000), 90},
		{"REST-VEN-ZIR", "Faceta em zircônia (por dente)", reais(2300), 90},
		{"REST-RECONSTR", "Reconstrução extensa em resina", reais(450), 60},
		{"REST-FILL-REPAIR", "Reparo de restauração", reais(150), 20},
		{"REST-SPLINT-OCC", "Placa miorrelaxante (placa de bruxismo)", reais(700), 60},
		{"REST-SPLINT-PERIO", "Contenção periodontal (por dente)", reais(200), 30},
	}},
	{"Endodontia", []defaultProcedure{
		{"ENDO-UNI", "Tratamento de canal unirradicular", reais(700), 60},
		{"ENDO-BI", "Tratamento de canal birradicular", reais(900), 75},
		{"ENDO-MULTI", "Tratamento de canal em molar", reais(1200), 90},
		{"ENDO-RETREAT", "Retratamento endodôntico", reais(1300), 90},
		{"ENDO-POST-FIBER", "Pino de fibra de vidro", reais(350), 45},
		{"ENDO-POST-METAL", "Núcleo metálico fundido", reais(450), 60},
		{"ENDO-URGENT", "Abertura coronária de urgência (pulpectomia)", reais(250), 30},
		{"ENDO-MED-REFRESH", "Troca de medicação intracanal", reais(150), 30},
		{"ENDO-APICOFORM", "Apicificação", reais(800), 75},
		{"ENDO-PED", "Tratamento de canal em dente decíduo", reais(450), 45},
	}},
	{"Periodontia", []defaultProcedure{
		{"PERIO-SCAL", "Raspagem supragengival", reais(200), 30},
		{"PERIO-RAR", "Raspagem e alisamento radicular (por quadrante)", reais(400), 60},
		{"PERIO-SURG", "Cirurgia periodontal", reais(1200), 90},
		{"PERIO-GRAFT", "Enxerto gengival", reais(1300), 75},
		{"PERIO-BONE", "Regeneração óssea guiada", reais(1800), 90},
		{"PERIO-MAINT", "Manutenção periodontal", reais(250), 45},
		{"PERIO-CURET-SEXT", "Curetagem (por sextante)", reais(250), 45},
		{"PERIO-STUDY", "Periograma (sondagem periodontal)", reais(200), 45},
		{"PERIO-SPLINT-RAR", "Contenção pós-raspagem", reais(400), 45},
		{"PERIO-GINGIV", "Gengivectomia", reais(600), 45},
		{"PERIO-SURG-RESECT", "Cirurgia periodontal ressectiva", reais(1400), 90},
		{"PERIO-SURG-REGEN", "Cirurgia periodontal regenerativa", reais(1800), 90},
	}},
	{"Cirurgia", []defaultProcedure{
		{"SURG-EXT-SIMPLE", "Extração simples", reais(250), 30},
		{"SURG-EXT-COMPLEX", "Extração complexa", reais(400), 45},
		{"SURG-EXT-3MOLAR", "Extração de terceiro molar", reais(600), 60},
		{"SURG-EXT-OST", "Extração cirúrgica com osteotomia", reais(800), 75},
		{"SURG-EXT-INCLUIDO", "Extração de dente incluso", reais(900), 60},
		{"SURG-IMP-TI", "Implante de titânio (por implante)", reais(3000), 90},
		{"SURG-IMP-ZIR", "Implante de zircônia (por implante)", reais(4500), 90},
		{"SURG-SINUS", "Levantamento de seio maxilar", reais(2500), 90},
		{"SURG-SINUS-CLOSED", "Levantamento de seio maxilar fechado (atraumático)", reais(1500), 60},
		{"SURG-BONE-GRAFT", "Enxerto ósseo", reais(1500), 75},
		{"SURG-BONE-VERT", "Aumento ósseo vertical", reais(2500), 90},
		{"SURG-BONE-HORIZ", "Aumento ósseo horizontal", reais(2000), 90},
		{"SURG-BONE-REGUL", "Regularização de rebordo", reais(600), 60},
		{"SURG-APEC", "Apicectomia", reais(900), 75},
		{"SURG-FREN", "Frenectomia", reais(500), 30},
		{"SURG-BIOPSY", "Biópsia", reais(500), 45},
		{"SURG-CONN-GRAFT", "Enxerto de tecido conjuntivo", reais(1300), 75},
		{"SURG-CROWN-LENGTH", "Aumento de coroa clínica", reais(900), 75},
		{"SURG-CYST", "Remoção de cisto", reais(1500), 90},
		{"SURG-PRP", "Plasma rico em plaquetas (PRF)", reais(500), 30},
		{"SURG-PERIIMP", "Tratamento de peri-implantite", reais(1200), 75},
	}},
	{"Prótese", []defaultProcedure{
		{"PROT-CROWN-MC", "Coroa metalocerâmica (por dente)", reais(1500), 90},
		{"PROT-CROWN-ZIR", "Coroa de zircônia (por dente)", reais(2000), 90},
		{"PROT-CROWN-DISI", "Coroa de dissilicato de lítio (por dente)", reais(2200), 90},
		{"PROT-CROWN-METAL", "Coroa metálica (por dente)", reais(900), 90},
		{"PROT-CROWN-PROV", "Coroa provisória (por dente)", reais(300), 45},
		{"PROT-CROWN-POST-ENDO", "Coroa em dente tratado endodonticamente", reais(1700), 90},
		{"PROT-CROWN-RECEMENT", "Recimentação de coroa (por dente)", reais(150), 20},
		{"PROT-CROWN-IMPL-MC", "Coroa metalocerâmica sobre implante", reais(2200), 90},
		{"PROT-CROWN-IMPL-ZIR", "Coroa de zircônia sobre implante", reais(2800), 90},
		{"PROT-CROWN-IMPL-PROV", "Coroa provisória sobre implante", reais(450), 45},
		{"PROT-HEAL-ABUT", "Cicatrizador (por implante)", reais(300), 30},
		{"PROT-DEF-ABUT", "Pilar protético (por implante)", reais(700), 30},
		{"PROT-BRIDGE-MC", "Ponte fixa metalocerâmica (por elemento)", reais(1500), 120},
		{"PROT-BRIDGE-ZIR", "Ponte fixa de zircônia (por elemento)", reais(2000), 120},
		{"PROT-BRIDGE-MARY", "Prótese adesiva (Maryland) (por elemento)", reais(1200), 90},
		{"PROT-FULL-SUP", "Prótese total superior", reais(2500), 90},
		{"PROT-FULL-INF", "Prótese total inferior", reais(2500), 90},
		{"PROT-PART-METAL", "Prótese parcial removível (PPR) metálica", reais(2200), 90},
		{"PROT-PART-ACR", "Prótese parcial removível provisória (acrílica)", reais(1000), 75},
		{"PROT-OVERDENT", "Overdenture sobre implantes", reais(6000), 120},
		{"PROT-REBASE", "Reembasamento de prótese", reais(400), 45},
		{"PROT-REPAIR", "Conserto de prótese", reais(250), 30},
		{"PROT-PROV-REMOV", "Prótese removível provisória", reais(900), 60},
		{"PROT-OCC-ADJ", "Ajuste oclusal", reais(200), 30},
	}},
	{"Ortodontia", []defaultProcedure{
		{"ORTO-METAL", "Aparelho fixo metálico (instalação)", reais(1200), 60},
		{"ORTO-CERAM", "Aparelho fixo estético (instalação)", reais(2000), 60},
		{"ORTO-LINGUAL", "Aparelho lingual (instalação)", reais(8000), 60},
		{"ORTO-INV-LITE", "Alinhadores invisíveis (caso simples)", reais(7000), 45},
		{"ORTO-INV-FULL", "Alinhadores invisíveis (caso completo)", reais(12000), 45},
		{"ORTO-REVIEW", "Manutenção ortodôntica mensal", reais(200), 30},
		{"ORTO-BRACK", "Reposição de bráquete (por dente)", reais(80), 20},
		{"ORTO-BRACK-CEMENT", "Colagem de bráquete (por dente)", reais(60), 15},
		{"ORTO-BRACK-DEBOND", "Remoção de aparelho fixo", reais(300), 45},
		{"ORTO-ATTACH", "Attachments de alinhador (por dente)", reais(100), 30},
		{"ORTO-SEPARATOR", "Separadores ortodônticos", reais(100), 20},
		{"ORTO-RET-FIX", "Contenção fixa", reais(400), 45},
		{"ORTO-RET-REM", "Contenção removível", reais(350), 30},
		{"ORTO-PALATAL-EXP", "Disjuntor palatino", reais(1200), 60},
		{"ORTO-TAD", "Mini-implante ortodôntico (por unidade)", reais(500), 30},
	}},
	{"Estética", []defaultProcedure{
		{"EST-BLAN-AMB", "Clareamento caseiro", reais(800), 30},
		{"EST-BLAN-CLIN", "Clareamento em consultório", reais(1200), 90},
		{"EST-BLAN-COMBO", "Clareamento combinado", reais(1600), 120},
		{"EST-MICROAB", "Microabrasão do esmalte (por dente)", reais(200), 45},
		{"EST-REMIN", "Remineralização estética", reais(250), 30},
		{"EST-COMP-AESTH", "Reconstrução estética em resina (por dente)", reais(600), 60},
		{"EST-PIG-REMOVE", "Remoção de manchas", reais(250), 30},
	}},
	{"Odontopediatria", []defaultProcedure{
		{"PED-FLUOR", "Aplicação de flúor infantil", reais(80), 15},
		{"PED-SEAL", "Selante infantil (por dente)", reais(80), 15},
		{"PED-FILL-TEMP", "Restauração em dente decíduo (por face)", reais(150), 30},
		{"PED-PULPOTOMY", "Pulpotomia", reais(400), 45},
		{"PED-PULPECTOMY", "Pulpectomia em dente decíduo", reais(450), 60},
		{"PED-CROWN-SS", "Coroa de aço pré-fabricada", reais(450), 45},
		{"PED-SPACE", "Mantenedor de espaço simples", reais(500), 45},
		{"PED-SPACE-COMPOUND", "Mantenedor de espaço composto", reais(800), 60},
		{"PED-EXT-TEMP", "Extração de dente decíduo", reais(180), 30},
	}},
}
