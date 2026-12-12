package skills

import _ "embed"

// PublishSkill contiene el archivo SKILL.md de click2site-publish embebido
// directamente en el binario.
//
//go:embed click2site-publish/SKILL.md
var PublishSkill []byte

// MakePageSkill contiene el archivo SKILL.md de click2site-make-page embebido
// directamente en el binario.
//
//go:embed click2site-make-page/SKILL.md
var MakePageSkill []byte
