package config

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configresolver"
	"github.com/go-playground/validator/v10"
	"github.com/go-viper/mapstructure/v2"
	"github.com/iancoleman/strcase"
	"go.uber.org/fx"
)

type Params struct {
	fx.In
	Specs     []Spec                    `group:"config_specs"`
	Resolvers []configresolver.Resolver `group:"config_resolvers"`
	Validate  *validator.Validate
}

type Result struct {
	fx.Out
	Resolved ResolvedConfig
}

func New(p Params) (r Result, err error) {
	resolvers := p.Resolvers
	sort.Slice(resolvers, func(i, j int) bool {
		if resolvers[i].Priority() == resolvers[j].Priority() {
			return strings.Compare(resolvers[i].Key(), resolvers[j].Key()) < 0
		}

		return resolvers[i].Priority() < resolvers[j].Priority()
	})

	res := &ResolvedConfig{
		NodeMap: make(map[string]ResolvedNode),
	}

	for _, spec := range p.Specs {
		resolved, resolveErr := resolveRootNode(resolvers, p.Validate, spec)
		if resolveErr != nil {
			err = resolveErr
			return
		}

		res.NodeMap[spec.Key] = resolved
	}

	r.Resolved = *res

	return
}

type Spec struct {
	Key          string
	DefaultValue interface{}
}

type ResolvedConfig struct {
	NodeMap map[string]ResolvedNode
}

func (r ResolvedConfig) Nodes() []ResolvedNode {
	nodes := make([]ResolvedNode, 0, len(r.NodeMap))
	for _, node := range r.NodeMap {
		nodes = append(nodes, node)
	}

	sortNodes(nodes)

	return nodes
}

type ResolvedNode struct {
	Spec
	IsStruct     bool
	ResolverKey  string
	Type         reflect.Type
	ParentPath   []string
	PathString   string
	StructKey    string
	Value        interface{}
	ValueRaw     interface{}
	ValueLabel   string
	DefaultLabel string
	ChildMap     map[string]ResolvedNode
}

func (r ResolvedNode) Children() []ResolvedNode {
	children := make([]ResolvedNode, 0, len(r.ChildMap))
	for _, child := range r.ChildMap {
		children = append(children, child)
	}

	sortNodes(children)

	return children
}

func sortNodes(nodes []ResolvedNode) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].IsStruct != nodes[j].IsStruct {
			return !nodes[i].IsStruct
		}

		return strings.Compare(nodes[i].Key, nodes[j].Key) < 0
	})
}

func resolveRootNode(
	resolvers []configresolver.Resolver,
	val *validator.Validate,
	spec Spec,
) (ResolvedNode, error) {
	return resolveStructNode(
		resolvers,
		val,
		[][]string{{}},
		spec.Key,
		nil,
		"",
		reflect.ValueOf(spec.DefaultValue),
	)
}

func resolveStructNode(
	resolvers []configresolver.Resolver,
	val *validator.Validate,
	parentPaths [][]string,
	key string,
	aliases []string,
	structKey string,
	value reflect.Value,
) (ResolvedNode, error) {
	if value.Type().Kind() != reflect.Struct {
		return ResolvedNode{}, errors.New("default value must be a struct")
	}

	thisPaths := expandPaths(parentPaths, key, aliases)
	primaryPath := thisPaths[0]
	defaultValue := value.Interface()
	children := make(map[string]ResolvedNode)

	for i := range value.Type().NumField() {
		field := value.Type().Field(i)
		fieldKey, fieldAliases := fieldConfigKeys(field)
		fieldValue := value.FieldByName(field.Name)

		switch field.Type.Kind() {
		case reflect.Struct:
			structResolved, err := resolveStructNode(
				resolvers,
				val,
				thisPaths,
				fieldKey,
				fieldAliases,
				field.Name,
				fieldValue,
			)
			if err != nil {
				return ResolvedNode{}, err
			}

			children[fieldKey] = structResolved
		default:
			dv := fieldValue.Interface()
			rv := dv

			var rk string

			leafPaths := expandPaths(thisPaths, fieldKey, fieldAliases)

			for _, resolver := range resolvers {
				matched := false

				for _, candidatePath := range leafPaths {
					resolved, ok, err := resolver.Resolve(candidatePath, field.Type)
					if err != nil {
						return ResolvedNode{}, err
					}

					if ok {
						rv = resolved
						rk = resolver.Key()
						matched = true

						break
					}
				}

				if matched {
					break
				}
			}

			children[fieldKey] = ResolvedNode{
				Spec: Spec{
					Key:          fieldKey,
					DefaultValue: dv,
				},
				ResolverKey:  rk,
				Type:         field.Type,
				ParentPath:   primaryPath,
				PathString:   strings.Join(appendPath(primaryPath, fieldKey), "."),
				StructKey:    field.Name,
				Value:        rv,
				ValueRaw:     rv,
				ValueLabel:   createValueLabel(rv),
				DefaultLabel: createValueLabel(dv),
			}
		}
	}

	valueMap := make(map[string]interface{}, len(children))
	for _, c := range children {
		valueMap[c.StructKey] = c.ValueRaw
	}

	resolvedValue := reflect.New(value.Type())
	decodeConfig := &mapstructure.DecoderConfig{
		Metadata: nil,
		Result:   resolvedValue.Interface(),
		MatchName: func(mapKey, fieldName string) bool {
			return mapKey == fieldName
		},
	}

	decoder, decoderErr := mapstructure.NewDecoder(decodeConfig)
	if decoderErr != nil {
		return ResolvedNode{}, decoderErr
	}

	if decodeErr := decoder.Decode(valueMap); decodeErr != nil {
		return ResolvedNode{}, decodeErr
	}

	if validateErr := val.Struct(resolvedValue.Interface()); validateErr != nil {
		return ResolvedNode{}, validateErr
	}

	return ResolvedNode{
		Spec: Spec{
			Key:          key,
			DefaultValue: defaultValue,
		},
		ParentPath: parentPaths[0],
		PathString: strings.Join(primaryPath, "."),
		StructKey:  structKey,
		IsStruct:   true,
		Type:       value.Type(),
		Value:      reflect.Indirect(resolvedValue).Interface(),
		ValueRaw:   valueMap,
		ChildMap:   children,
	}, nil
}

func appendPath(base []string, segment string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = segment

	return out
}

func expandPaths(parentPaths [][]string, primary string, aliases []string) [][]string {
	out := make([][]string, 0, len(parentPaths)*(1+len(aliases)))

	for _, p := range parentPaths {
		out = append(out, appendPath(p, primary))
	}

	for _, alias := range aliases {
		for _, p := range parentPaths {
			out = append(out, appendPath(p, alias))
		}
	}

	return out
}

// fieldConfigKeys resolves a struct field's canonical snake_case config key and optional
// fallback aliases. A `config:"primary,alias1,..."` tag overrides the default name.
func fieldConfigKeys(field reflect.StructField) (primary string, aliases []string) {
	if tag := strings.TrimSpace(field.Tag.Get("config")); tag != "" {
		for _, raw := range strings.Split(tag, ",") {
			key := strings.TrimSpace(raw)
			if key == "" {
				continue
			}

			if primary == "" {
				primary = key
			} else if key != primary {
				aliases = append(aliases, key)
			}
		}

		if primary != "" {
			return primary, aliases
		}
	}

	primary = snakeCaseFieldName(field.Name)

	legacy := strcase.ToSnake(field.Name)
	if legacy != primary {
		aliases = append(aliases, legacy)
	}

	return primary, aliases
}

func snakeCaseFieldName(name string) string {
	normalized := strings.NewReplacer(
		"IDs", "Ids",
		"URLs", "Urls",
		"IPs", "Ips",
	).Replace(name)

	return strcase.ToSnake(normalized)
}

func createValueLabel(value interface{}) string {
	var label string

	switch value.(type) {
	case string:
		label = fmt.Sprintf("'%s'", value)
	default:
		label = fmt.Sprintf("%v", value)
	}

	if len(label) > 20 {
		label = label[:20] + "..."
	}

	return label
}
