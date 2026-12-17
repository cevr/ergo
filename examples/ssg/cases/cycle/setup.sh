cp -R "$1/../../testdata/site" site
echo '{{ include page }}' > site/templates/head.html
