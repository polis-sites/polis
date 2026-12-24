#compdef polis
# Zsh completion for polis CLI: the Go CLI's commands and flags
#
# zsh loads a completion by its file name, so this file has to be reachable as
# _polis in a directory on your fpath:
#   mkdir -p ~/.zsh/completions
#   cp /path/to/polis/completions/polis.zsh ~/.zsh/completions/_polis
# and in ~/.zshrc:
#   fpath=(~/.zsh/completions $fpath)
#   autoload -Uz compinit && compinit
#
# Or source it in ~/.zshrc, after compinit:
#   source /path/to/polis/completions/polis.zsh

_polis() {
    local -a commands=(
        'about:Show site, versions, config, keys, discovery info'
        'actor:The registry of system actors this operator runs'
        'attest:Signed claims about other people and works'
        'blessing:Manage comment blessings'
        'branch:Turn an export of your site into a new site at a new address'
        'clone:Copy someone else'"'"'s site locally to read offline'
        'comment:Write, sign and send comments on other people'"'"'s posts'
        'did:Show or write the site'"'"'s DID document (.well-known/did.json)'
        'discover:Check followed authors for new content'
        'dm:Direct messages'
        'extract:Reconstruct a specific version of a file'
        'follow:Follow an author'
        'help:Show the help for a command'
        'index:View content index'
        'init:Initialize polis directory structure'
        'license:Show or state the terms your work may be used under'
        'mcp:Serve MCP over stdio for an agent on this machine (token in POLIS_TOKEN)'
        'notifications:View and manage notifications'
        'post:Create a new post'
        'preview:Preview a post or comment with signature verification'
        'projection:Websites authorised to display this site'
        'rebuild:Rebuild the content index'
        'recover:Sign a sign-in recovery challenge with your recovery key'
        'register:Register site with discovery service'
        'render:Render markdown to HTML'
        'republish:Update an already-published file'
        'rotate-key:Generate a new keypair and record the handover in the key history'
        'serve:Start local web server (bundled binary only)'
        'site:Change the site'"'"'s name, language, avatar, theme and settings'
        'tag:Manage content tags'
        'unfollow:Unfollow an author'
        'unpublish:Remove a published post or comment'
        'unregister:Unregister site from discovery service'
        'validate:Check a site: signatures, index, policies, keys, bundle'
        'version:Print CLI version'
    )
    # Every command takes these.
    local -a common=(
        '--json[Output in JSON format]'
        '--help[Show help]'
    )
    local -a subcommands

    # The command comes after any global options (--json, --data-dir <path>).
    # Drop them, so that words[1] is what was typed before the word completed.
    shift words; (( CURRENT-- ))
    while (( CURRENT > 1 )); do
        case $words[1] in
            --json) shift words; (( CURRENT-- )) ;;
            --data-dir)
                if (( CURRENT == 2 )); then
                    _files -/
                    return
                fi
                shift 2 words; (( CURRENT -= 2 )) ;;
            *) break ;;
        esac
    done
    if (( CURRENT == 1 )); then
        if [[ $PREFIX == -* ]]; then
            local -a globals=('--json:Output in JSON format' '--data-dir:Site data directory' '--help:Show help')
            _describe -o 'global options' globals
        else
            _describe -t commands 'polis commands' commands
        fi
        return
    fi

    local cmd=$words[1]
    case $cmd in
        actor)
            subcommands=(
                'register:Add or update an actor in the registry'
                'withdraw:Remove an actor, permanently'
                'list:Show the registry'
                'verify:Check the registry or a signed action'
                'announce:Announce a registered actor'
                'declare-operator:Name the operator accountable for this actor'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                register) _arguments $common \
                    '--authority[Whose authority the actor exercises]:authority:(operator user)' \
                    '*--expects[An action type expected of it]:type:' \
                    '--countersign-with[The actor'"'"'s own site directory]:directory:_files -/' \
                    '--no-attest[Skip the permanent agent-disclosure record]' \
                    '--no-announce[Skip the network announcement]' \
                    '1:domain:' ;;
                withdraw) _arguments $common \
                    '--no-attest[Skip the permanent withdrawal record]' \
                    '--no-announce[Skip the network announcement]' \
                    '1:domain:' ;;
                verify) _arguments $common \
                    '--tenants-dir[Check each listed actor'"'"'s site under this directory]:directory:_files -/' \
                    '--operator[Ask this operator, not the one the signer claims]:domain:' \
                    '--custody[Check this site'"'"'s own custody records]:domain:' \
                    '--ds[Discovery service to read events from]:url:' \
                    '1:signed action:_files' ;;
                announce|declare-operator) _arguments $common '1:domain:' ;;
                *) _arguments $common ;;
            esac
            ;;
        attest)
            subcommands=(
                'issue:Issue a new attestation'
                'list:List attestations this site has issued'
                'show:Show one attestation'
                'verify:Verify issued attestations'
                'withdraw:Retract a claim you issued'
                'register:Announce a record to the discovery service'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                issue) _arguments $common \
                    '--predicate[What is being asserted, fully qualified]:predicate:' \
                    '--subject[What the claim is about (an https URL)]:url:' \
                    '--subject-type[A party (identity) or a work (uri)]:type:(identity uri)' \
                    '--subject-version[Pin a uri subject to exact bytes]:sha256\:<hex>:' \
                    '*--payload[Predicate-specific detail]:key=value:' \
                    '--asserted[Time of the claim, RFC 3339]:time:' ;;
                list) _arguments $common ;;
                *) _arguments $common '1:id:' ;;
            esac
            ;;
        blessing)
            subcommands=(
                'requests:List pending blessing requests'
                'grant:Grant a blessing request'
                'deny:Deny a blessing request'
                'beseech:Send a pending comment of yours again'
                'sync:Sync blessed comments from discovery service'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                grant|deny|beseech) _arguments $common '1:content hash:' ;;
                *) _arguments $common ;;
            esac
            ;;
        branch)
            if (( CURRENT == 2 )) && [[ $PREFIX != -* ]]; then
                subcommands=(
                    'deploy:Put a branched site live on a host'
                    'announce:Tell your discovery service where this site was branched from'
                )
                _describe -t subcommands 'branch subcommands' subcommands
                _files
                return
            fi
            case $words[2] in
                deploy)
                    shift words; (( CURRENT-- ))
                    _arguments $common \
                        '--config[A file of the deploy settings]:file:_files' \
                        '--platform[Where to deploy]:platform:' \
                        '--token-file[A file holding your API token for the platform]:file:_files' \
                        '--team[The team (account) to create the instance in]:team:' \
                        '--region[Where the store lives]:region:' \
                        '--project[The name of the instance]:name:' \
                        '--build[Deploy this local build output]:directory:_files -/' \
                        '--wait[How long to wait for the pages, e.g. 5m]:duration:' \
                        '1:branch output:_files -/' ;;
                announce) _arguments $common ;;
                *) _arguments $common \
                    '--to[The new address (https://…)]:url:' \
                    '--out[Directory for the new site]:directory:_files -/' \
                    '--archive[Write a zip archive instead]:file:_files' \
                    '--from-domain[The origin'"'"'s domain]:domain:' \
                    '--without-private[Reset the private residue to defaults]' \
                    '--recovery-key[Where to write the recovery key]:file:_files' \
                    '--custody[Which key you keep]:custody:(server)' \
                    '1:export:_files' ;;
            esac
            ;;
        clone)
            _arguments $common \
                '--full[Re-download all content]' \
                '--diff[Only download new/changed content]' \
                '1:url:' \
                '2:directory:_files -/'
            ;;
        comment)
            subcommands=(
                'draft:Create a comment draft replying to a post'
                'sign:Sign a draft, publish it and send it for blessing'
                'send:Send a pending comment again'
                'list:List comments, by status'
                'sync:Check pending comments'"'"' blessing status'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                draft) _arguments $common '1:post url:' ;;
                sign|send) _arguments $common '1:comment id:' ;;
                list) _arguments $common '1:status:(drafts pending blessed denied all)' ;;
                *) _arguments $common ;;
            esac
            ;;
        did)
            _arguments $common \
                '--host[Canonical host]:host:' \
                '--write[(Re)generate .well-known/did.json]'
            ;;
        discover)
            _arguments $common '--author[Check a specific author]:url:'
            ;;
        dm)
            subcommands=(
                'list:List DM conversations'
                'read:Read messages in a conversation'
                'send:Send a DM to a recipient'
                'retry:List messages that were not delivered'
                'key:Show a recipient'"'"'s messages-key fingerprint beside yours'
                'accept-key:Accept a recipient'"'"'s changed messages key by its fingerprint'
                'config:Show the DM rules in your policy files'
                'decrypt:Decrypt and print your messages'
                'publish-key:Publish (or create) your messages key'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                read|retry) _arguments $common '1:conversation id:' ;;
                send) _arguments $common '1:recipient url:' '*:message:' ;;
                key) _arguments $common '1:url:' ;;
                accept-key) _arguments $common '1:url:' '2:fingerprint:' ;;
                decrypt) _arguments $common \
                    '--phrase[Unlock with your recovery phrase]' \
                    '--conversation[Only this conversation]:conversation id:' ;;
                publish-key) _arguments $common \
                    '--create[Make the keyring even if a messages key is published]' ;;
                *) _arguments $common ;;
            esac
            ;;
        extract)
            _arguments $common '1:file:_files' '2:version hash:'
            ;;
        follow|unfollow)
            _arguments $common '1:author url:'
            ;;
        help)
            (( CURRENT == 2 )) && _describe -t commands 'polis commands' commands
            ;;
        init)
            _arguments $common \
                '--site-title[Site display name]:title:' \
                '--author[Your name, as readers see it]:name:' \
                '--email[Email address (private by default)]:email:' \
                '--theme[Initial theme]:theme:' \
                '--license[Terms for your posts]:terms:(reserved open none)'
            ;;
        license)
            _arguments $common \
                '1:terms:((reserved\:"Read and quote with a link; no AI training" open\:"Anyone may use it for anything" none\:"State no terms"))'
            ;;
        mcp)
            _arguments $common '--site[The site address]:address:'
            ;;
        notifications)
            subcommands=(
                'list:List notifications'
                'clear:Delete local notification state'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                list) _arguments $common \
                    '--all[Show read notifications too]' \
                    '-a[Show read notifications too]' ;;
                *) _arguments $common ;;
            esac
            ;;
        post)
            _arguments $common \
                '--filename[Published filename]:filename:' \
                '--license[Terms for this post]:terms:(reserved open none)' \
                '--path[The address of the post, e.g. /writing/my-post]:path:' \
                '1:file:_files'
            ;;
        preview)
            _arguments $common '1:url:'
            ;;
        projection)
            subcommands=(
                'check:See whether a website names this site yet'
                'add:Authorise a website to display this site'
                'list:The websites this site has authorised'
                'remove:Withdraw one'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                list) _arguments $common ;;
                *) _arguments $common '1:domain:' ;;
            esac
            ;;
        rebuild)
            _arguments $common \
                '--posts[Rebuild the post entries in index.jsonl]' \
                '--comments[Rebuild the comment entries and reconcile blessed.json]' \
                '--tags[Rebuild the tag entries in index.jsonl]' \
                '--attestations[Rebuild the attestation entries in index.jsonl]' \
                '--all[Rebuild every content type]'
            ;;
        recover)
            subcommands=('sign:Sign a recovery challenge')
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            _arguments $common \
                '--domain[The site you are signing in to]:host:' \
                '--challenge[The challenge, as a file]:file:_files' \
                '--key[Your recovery key]:file:_files'
            ;;
        register)
            _arguments $common \
                '--allow-display-website[Register even if the domain displays another polis site]'
            ;;
        render)
            _arguments $common '--force[Force re-render all files]'
            ;;
        republish)
            _arguments $common \
                '--path[A new address, or default]:path:' \
                '1:file:_files'
            ;;
        serve)
            _arguments $common \
                '-d[Site directory to serve]:directory:_files -/' \
                '--data-dir[Site directory to serve]:directory:_files -/' \
                '-p[Port to bind on localhost]:port:' \
                '--port[Port to bind on localhost]:port:' \
                '--dev[Developer mode: enable the localhost messaging UI]' \
                '--owner[Serve your own site (the default)]' \
                '--mirror[Serve a read-only clone]' \
                '--editor[Editor surface (the default for your own site)]' \
                '--reader[Reader surface]'
            ;;
        site)
            subcommands=(
                'set:Change one of the site'"'"'s settings'
                'rewrite-unsigned:Rewrite a signed file unsigned (never signs)'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            if [[ $words[1] == rewrite-unsigned ]]; then
                _arguments $common '1:file:_files'
                return
            fi
            subcommands=(
                'author-name:The name shown on your site'
                'language:The language the site is written in (fr, pt-BR)'
                'avatar:Your mark'"'"'s colours and pattern'
                'theme:Another of the site'"'"'s themes'
                'fonts:The site'"'"'s own fonts, or the reader'"'"'s'
                'widget:The comment and follow widget'
                'following-latest:Whether the following page asks each site for its latest post'
                'hosting:Where the pages are published: a file host or a polis server'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                avatar) _arguments $common \
                    '--bg[Background colour]:colour:' \
                    '--fg[Foreground colour]:colour:' \
                    '--border[Border colour]:colour:' \
                    '--border-w[Border width]:width:(0 1 2 3)' \
                    '--pattern[Pattern]:pattern:(none rings cross grid dots stripes diamond halves)' \
                    '--pattern-color[Pattern colour]:colour:' \
                    '--clear[Remove the custom avatar]' ;;
                fonts) _arguments $common '1:fonts:(site system)' ;;
                widget|following-latest) _arguments $common '1:value:(on off)' ;;
                hosting) _arguments $common '1:hosting:(auto static server)' ;;
                *) _arguments $common '1:value:' ;;
            esac
            ;;
        tag)
            subcommands=(
                'list:List all tags'
                'show:Show targets for a tag'
                'apply:Tag content with a tag name'
                'remove:Remove a target from a tag'
                'delete:Delete an entire tag'
            )
            _polis_subcommand && return
            shift words; (( CURRENT-- ))
            case $words[1] in
                show|delete) _arguments $common '1:tag name:' ;;
                apply|remove) _arguments $common '1:tag name:' '2:target uri:' ;;
                *) _arguments $common ;;
            esac
            ;;
        unpublish)
            _arguments $common \
                '--yes[Skip the confirmation prompt]' \
                '-y[Skip the confirmation prompt]' \
                '--url[Unpublish only this discovery-service URL, touching no file]:url:' \
                '--type[Content type for the URL]:type:(pub.polis.post pub.polis.comment)' \
                '1:file:_files'
            ;;
        unregister)
            _arguments $common \
                '--force[Skip the confirmation prompt]' \
                '-f[Skip the confirmation prompt]'
            ;;
        validate)
            _arguments $common \
                '--all[Over the network, check every item, not only the newest 300]' \
                '1:directory or url:_files -/'
            ;;
        about|index|rotate-key|version)
            _arguments $common
            ;;
    esac
}

# Completes the word after the command from subcommands; returns 1 when that
# word is already typed. The caller then drops the command, so that words[1] is
# the subcommand (a change made here would be undone on return).
_polis_subcommand() {
    (( CURRENT == 2 )) || return 1
    if [[ $PREFIX == -* ]]; then
        _arguments $common
    else
        _describe -t subcommands "$words[1] subcommands" subcommands
    fi
    return 0
}

if [[ $funcstack[1] == _polis ]]; then
    _polis "$@" # autoloaded from the fpath: this file is the function's body
else
    compdef _polis polis # sourced
fi
