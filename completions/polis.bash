# Bash completion for polis CLI: the Go CLI's commands and flags
# Source this file in your ~/.bashrc:
#   source /path/to/polis/completions/polis.bash
#
# Or copy to ~/.local/share/bash-completion/completions/polis for auto-loading

_polis_completion() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local prev="${COMP_WORDS[COMP_CWORD-1]}"
    COMPREPLY=()

    local commands="about actor attest blessing branch clone comment did discover dm extract follow
        help index init license mcp notifications post preview
        projection rebuild recover register render republish rotate-key serve site tag unfollow
        unpublish unregister validate version"

    # The command comes after any global options (--json, --data-dir <path>).
    local pos=1
    while [[ $pos -lt $COMP_CWORD ]]; do
        case "${COMP_WORDS[pos]}" in
            --json) pos=$((pos + 1)) ;;
            --data-dir) pos=$((pos + 2)) ;;
            *) break ;;
        esac
    done
    if [[ $pos -gt $COMP_CWORD ]]; then
        return # the value of --data-dir: a directory, from "-o default"
    fi
    if [[ $pos -eq $COMP_CWORD ]]; then
        COMPREPLY=($(compgen -W "$commands --json --data-dir --help" -- "$cur"))
        return
    fi

    local cmd="${COMP_WORDS[pos]}"
    local arg=$((COMP_CWORD - pos)) # 1 is the word after the command
    local sub=""
    [[ $arg -ge 2 ]] && sub="${COMP_WORDS[pos + 1]}"

    # The value of a flag that takes one of a few words.
    local values=""
    case "$cmd $prev" in
        "init --license"|"post --license") values="reserved open none" ;;
        "branch --custody") values="server" ;;
        "attest --subject-type") values="identity uri" ;;
        "actor --authority") values="operator user" ;;
        "site --pattern") values="none rings cross grid dots stripes diamond halves" ;;
        "unpublish --type") values="pub.polis.post pub.polis.comment" ;;
    esac
    if [[ -n "$values" ]]; then
        COMPREPLY=($(compgen -W "$values" -- "$cur"))
        return
    fi

    # Subcommands and other fixed words, by command and position.
    local words=""
    if [[ $arg -eq 1 ]]; then
        case $cmd in
            actor) words="register withdraw list verify announce declare-operator" ;;
            attest) words="issue list show verify withdraw register" ;;
            blessing) words="beseech deny grant requests sync" ;;
            branch) words="deploy announce" ;;
            comment) words="draft sign send list sync" ;;
            dm) words="list read send retry key accept-key config decrypt publish-key" ;;
            help) words="$commands" ;;
            license) words="reserved open none" ;;
            notifications) words="list clear" ;;
            projection) words="check add list remove" ;;
            recover) words="sign" ;;
            site) words="set rewrite-unsigned" ;;
            tag) words="list show apply remove delete" ;;
        esac
    elif [[ $arg -eq 2 ]]; then
        case "$cmd $sub" in
            "comment list") words="drafts pending blessed denied all" ;;
            "site set") words="author-name language avatar theme fonts widget following-latest hosting" ;;
        esac
    elif [[ $arg -eq 3 && "$cmd $sub" == "site set" ]]; then
        case "${COMP_WORDS[pos + 2]}" in
            fonts) words="site system" ;;
            widget|following-latest) words="on off" ;;
            hosting) words="auto static server" ;;
        esac
    fi

    # Flags. Offered once a "-" is typed, or where no fixed word fits; an empty
    # answer falls back to file completion ("-o default").
    if [[ "$cur" == -* ]]; then
        local opts=""
        case $cmd in
            actor)
                case $sub in
                    register) opts="--authority --expects --countersign-with --no-attest --no-announce" ;;
                    withdraw) opts="--no-attest --no-announce" ;;
                    verify) opts="--tenants-dir --operator --custody --ds" ;;
                esac
                ;;
            attest)
                [[ "$sub" == "issue" ]] && opts="--predicate --subject --subject-type --subject-version --payload --asserted"
                ;;
            branch)
                case $sub in
                    deploy) opts="--config --platform --token-file --team --region --project --build --wait" ;;
                    announce) ;;
                    *) opts="--to --out --archive --from-domain --without-private --recovery-key --custody" ;;
                esac
                ;;
            clone) opts="--full --diff" ;;
            did) opts="--write --host" ;;
            discover) opts="--author" ;;
            dm)
                case $sub in
                    decrypt) opts="--phrase --conversation" ;;
                    publish-key) opts="--create" ;;
                esac
                ;;
            init) opts="--site-title --author --email --theme --license" ;;
            mcp) opts="--site" ;;
            notifications) [[ "$sub" == "list" ]] && opts="--all -a" ;;
            post) opts="--filename --license --path" ;;
            rebuild) opts="--posts --comments --tags --attestations --all" ;;
            recover) [[ "$sub" == "sign" ]] && opts="--domain --challenge --key" ;;
            register) opts="--allow-display-website" ;;
            render) opts="--force" ;;
            republish) opts="--path" ;;
            serve) opts="--data-dir -d --port -p --dev --mirror --owner --reader --editor" ;;
            site)
                [[ "$sub" == "set" && "${COMP_WORDS[pos + 2]}" == "avatar" ]] &&
                    opts="--bg --fg --border --border-w --pattern --pattern-color --clear"
                ;;
            unpublish) opts="--yes -y --url --type" ;;
            unregister) opts="--force -f" ;;
            validate) opts="--all" ;;
        esac
        words="$opts --json --help"
    fi

    [[ -n "$words" ]] && COMPREPLY=($(compgen -W "$words" -- "$cur"))
}

# -o default: fall back to default completion (files) when COMPREPLY is empty
# -o bashdefault: fall back to bash default completions (variables, etc.)
complete -o default -o bashdefault -F _polis_completion polis
