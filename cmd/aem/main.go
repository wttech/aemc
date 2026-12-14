package main

import (
	"fmt"
	"os"

	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/gitx"
	"github.com/wttech/aemc/pkg/common/osx"
)

func main() {
	// started by git to answer a credential prompt while 'cloudmanager repository publish' pushes
	if answer, ok := gitx.AskpassAnswer(os.Args, os.Getenv); ok {
		fmt.Println(answer)
		return
	}
	if err := applyBootstrapFlags(parseBootstrapFlags(os.Args[1:])); err != nil {
		log.Fatal(err)
	}
	osx.EnvVarsLoad()

	cli := NewCLI()
	cli.MustExec()
}
