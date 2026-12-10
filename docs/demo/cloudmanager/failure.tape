# Cloud Manager demo: a failed build explains itself in the job log (recorded by record.sh; the data is synthetic).
Output docs/demo/cloudmanager/failure.gif
Source docs/demo/cloudmanager/setup.tape

Type "# A broken build: the error is right in the job log"
Enter
Type "aem cm pipeline run --pipeline 'Dev Deploy' --ref feature/broken --await"
Sleep 1s
Enter
Sleep 9s

Type "# ...and CI gets an exit code to act on (2: failed)"
Enter
Type "echo $?"
Sleep 0.5s
Enter
Sleep 4s
