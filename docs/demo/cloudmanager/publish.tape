# Cloud Manager demo: code to Cloud Manager git in one command, then a build of exactly that commit (recorded by record.sh; the data is synthetic).
Output docs/demo/cloudmanager/publish.gif
Source docs/demo/cloudmanager/setup.tape

Type "# The project from your own git to Cloud Manager git: one command, no second remote"
Enter
Type "aem cm repository publish --pipeline 'Dev Deploy'"
Sleep 1s
Enter
Sleep 4s

Type "# Again: nothing changed, nothing pushed"
Enter
Type "aem cm repository publish --pipeline 'Dev Deploy'"
Sleep 1s
Enter
Sleep 4s

Type "# Build and deploy exactly that commit"
Enter
Type "aem cm pipeline run --pipeline 'Dev Deploy' --commit 923dc59 --await"
Sleep 1s
Enter
Sleep 16s
