//go:build !windows

package cleanup

import (
	"fmt"
	"os"

	"prioriza-ops-cli/internal/winops"
)

type osRecycler struct {
	cmd winops.Commander
}

func (osRecycler) Recycle(path string) error {
	return os.Remove(path)
}

type osCompanyReader struct {
	cmd winops.Commander
}

func (osCompanyReader) CompanyName(string) (string, error) {
	return "", fmt.Errorf("leitura de CompanyName disponível apenas no Windows; injete um leitor nos testes")
}
