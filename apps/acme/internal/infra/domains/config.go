package domains

const (
	key string = "acme.domains"
)

type Configurator interface {
	Get(key string, value any) error
}

func New(cnf Configurator) (_ []string, err error) {
	domains := make([]string, 0)
	if err = cnf.Get(key, &domains); err != nil {
		return nil, err
	}

	return domains, nil
}
