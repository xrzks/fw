# fw completions for fish: fw completion fish > ~/.config/fish/completions/fw.fish

# Asks the fw binary for completions and turns its `value:description`
# lines into fish's tab-separated form.
function __fw_complete
    set -l args (commandline -opc)[2..-1]
    set -l current (commandline -ct)
    if string match -q -- '-*' $current
        set -a args $current
    end
    set -l out (command fw $args --generate-shell-completion 2>/dev/null)
    # Commands that take files print nothing, so offer paths instead.
    if test (count $out) -eq 0; and not string match -q -- '-*' $current
        __fish_complete_path $current
        return
    end
    string replace -r -- '^([^:]+):' '$1'\t $out
end

complete -c fw -e
complete -c fw -f -a '(__fw_complete)'
