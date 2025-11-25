# fish completions for obrol

function __obrol_default_config --description 'Default obrol config path'
    if test -n "$HOME"
        echo "$HOME/.config/obrol/config.toml"
    end
end

function __obrol_find_config --description 'Resolve -c config path from current commandline'
    set -l toks (commandline -opc)
    set -l cfg ""
    for i in (seq (count $toks))
        if test (string match -r '^-$' -- $toks[$i])
            # ignore solitary dash
            continue
        end
        if test $toks[$i] = '-c'
            set -l j (math $i + 1)
            if test $j -le (count $toks)
                set cfg $toks[$j]
                break
            end
        end
    end
    if test -z "$cfg"
        set cfg (__obrol_default_config)
    end
    echo $cfg
end

function __obrol_names --description 'List contact names for completion'
    # Ensure obrol exists
    type -q obrol; or return
    set -l cfg (__obrol_find_config)
    if test -z "$cfg"; or not test -f "$cfg"
        return
    end
    # Extract the first column by removing from the first occurrence of 2+ spaces to end.
    # Skip header line. Silence stderr in case of config errors.
    command obrol -c "$cfg" list 2>/dev/null | sed -E '1d; s/[[:space:]]{2,}.*$//'
end

# Global options
complete -c obrol -s c -d 'Path to config file' -r -a '(__fish_complete_path)' -f

# Subcommands
complete -c obrol -n '__fish_use_subcommand' -a list -d 'List contacts' -f
complete -c obrol -n '__fish_use_subcommand' -a add -d 'Add a new contact' -f
complete -c obrol -n '__fish_use_subcommand' -a update -d 'Update an existing contact' -f
complete -c obrol -n '__fish_use_subcommand' -a note -d 'Add a note to a contact' -f
complete -c obrol -n '__fish_use_subcommand' -a touch -d 'Set last contact to today' -f

# add flags
complete -c obrol -n '__fish_seen_subcommand_from add' -l email -d 'Email address' -r
complete -c obrol -n '__fish_seen_subcommand_from add' -l phone -d 'Phone number' -r
complete -c obrol -n '__fish_seen_subcommand_from add' -l location -d 'Location' -r
complete -c obrol -n '__fish_seen_subcommand_from add' -l last-contact -d 'Last contact (YYYY-MM-DD)' -r

# update flags
complete -c obrol -n '__fish_seen_subcommand_from update' -l email -d 'New email' -r
complete -c obrol -n '__fish_seen_subcommand_from update' -l phone -d 'New phone' -r
complete -c obrol -n '__fish_seen_subcommand_from update' -l location -d 'New location' -r
complete -c obrol -n '__fish_seen_subcommand_from update' -l last-contact -d 'New last contact (YYYY-MM-DD)' -r

# update contact name suggestions (non-strict position)
complete -c obrol -n '__fish_seen_subcommand_from update' -a '(__obrol_names)' -d 'Contact name' -f

# note flags
complete -c obrol -n '__fish_seen_subcommand_from note' -s m -l message -d 'Note line (repeatable)' -r
complete -c obrol -n '__fish_seen_subcommand_from note' -s f -l file -d 'Read note from file' -r
complete -c obrol -n '__fish_seen_subcommand_from note' -l stdin -d 'Read note from stdin'
complete -c obrol -n '__fish_seen_subcommand_from note' -s e -l edit -d 'Open $EDITOR to compose'
complete -c obrol -n '__fish_seen_subcommand_from note' -l date -d 'Override date (YYYY-MM-DD)' -r
complete -c obrol -n '__fish_seen_subcommand_from note' -l prepend -d 'Prepend note instead of append'
complete -c obrol -n '__fish_seen_subcommand_from note' -l touch -d 'Also update last contact to today'
complete -c obrol -n '__fish_seen_subcommand_from note' -a '(__obrol_names)' -d 'Contact name' -f

# touch contact name suggestions
complete -c obrol -n '__fish_seen_subcommand_from touch' -a '(__obrol_names)' -d 'Contact name' -f
