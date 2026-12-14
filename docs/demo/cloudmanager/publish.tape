# Cloud Manager demo: code to Cloud Manager git and a build of exactly that commit in one command (recorded by record.sh; the data is synthetic).
Output docs/demo/cloudmanager/publish.gif
Source docs/demo/cloudmanager/setup.tape

Type "# The project from your own git to Cloud Manager git, deployed exactly as pushed: one command"
Enter
Type "aem cm pipeline run --pipeline 'Dev Deploy' --publish --await"
Sleep 1s
Enter
Sleep 18s

Type "# Code only, e.g. for a pipeline the push starts: nothing changed, nothing pushed"
Enter
Type "aem cm repository publish --pipeline 'Dev Deploy'"
Sleep 1s
Enter
Sleep 5s
