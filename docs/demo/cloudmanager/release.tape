# Cloud Manager demo: a release to production in one command (recorded by record.sh; the data is synthetic).
Output docs/demo/cloudmanager/release.gif
Source docs/demo/cloudmanager/setup.tape

Type "# Release to production from CI: one command, no clicking in Cloud Manager"
Enter
Type "aem cm pipeline run --pipeline 'Prod Deploy' --ref release/1.4 --await \"
Enter
Type "  --if-busy cancel \"
Enter
Type "  --auto-advance approval:prod"
Sleep 1.5s
Enter
Sleep 16s

Type '# Steps at a glance; with --file "$GITHUB_STEP_SUMMARY" the same goes to the CI job summary'
Enter
Type "aem cm execution summary --pipeline 'Prod Deploy' --execution 4202 -V summary"
Sleep 1s
Enter
Sleep 7s
