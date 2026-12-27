// Only for the local simulator. No secrets or real authentication here.
package main

import "errors"

func protect(b []byte, save bool) ([]byte, error) { return nil, errors.New("Disponível no Windows.") }
func openLink(url string) error                   { return errors.New("Autorização indisponível no simulador.") }
