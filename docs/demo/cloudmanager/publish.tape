# Cloud Manager demo: code to Cloud Manager git in one command, then a build of exactly that commit (recorded by record.sh; the data is synthetic).
Output docs/demo/cloudmanager/publish.gif
Source docs/demo/cloudmanager/setup.tape

Type "# Code to Cloud Manager git: the folder as it is on disk, also the git-ignored clone 'core'"
Enter
Type "aem cm repository publish --pipeline 'Dev Deploy' --dir cloud"
Sleep 1s
Enter
Sleep 4s

Type "# Again: nothing changed, nothing pushed"
Enter
Type "aem cm repository publish --pipeline 'Dev Deploy' --dir cloud"
Sleep 1s
Enter
Sleep 4s

Type "# Build and deploy exactly that commit (in CI: publish -V commit)"
Enter
Type "aem cm pipeline run --pipeline 'Dev Deploy' --commit 7b716b9 --await"
Sleep 1s
Enter
Sleep 16s
