package httpclient

import (
	"github.com/loopopen/shoot/internal/shoot"
)

type TmplData struct {
	*shoot.TmplDataBase
	MethodList        []string
	SigMap            map[string]string
	HTTPMethodMap     map[string]string
	PathMap           map[string]string
	AliasMap          map[string]map[string]string
	PathParamsMap     map[string][]string
	QueryParamsMap    map[string][]string
	QueryOptMap       map[string]map[string]string
	IsParamPtrMap     map[string]map[string]bool
	ReturnResultMap   map[string]returnModel // success model; also the shared model when no error model is declared
	ReturnErrorMap    map[string]returnModel // non-2xx model, present only when the method returns two models
	ErrReturnMap      map[string]string
	BodyParamMap      map[string]string
	QueryDictMap      map[string]string
	DefaultHeaders    map[string]map[string]string
	StaticHeaders     map[string]string
	MethodHeadersMap  map[string]map[string]string
	CtxParamMap       map[string]string
	RequestOptionsMap map[string]string
	BodyHTTPMethods   []string
	ResponseMap       map[string]bool
	StreamResponseMap map[string]bool
}

func NewTmplData(cmdline, version string) *TmplData {
	return &TmplData{
		TmplDataBase: shoot.NewTmplDataBase(cmdline, version),
	}
}

type Flags struct {
	sign string
}

// returnModel is one decoded JSON return value.
type returnModel struct {
	Type  string
	IsPtr bool
}
