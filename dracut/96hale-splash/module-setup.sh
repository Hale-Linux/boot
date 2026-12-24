#!/usr/bin/bash
# The boot screen of Hale: the program that tells it the language and the keyboard layout.

check() {
    [[ -f ${dracutsysrootdir-}/usr/share/plymouth/themes/hale/hale.plymouth ]] || return 1
    require_binaries plymouthd plymouth
}

depends() {
    echo plymouth
}

install() {
    inst_multiple cp
    inst_simple /usr/libexec/hale/hale-splash
    inst_simple /usr/lib/systemd/system/plymouth-start.service.d/50-hale.conf

    # Plymouth's script plugin crashes at the first picture when it cannot draw text, and with it
    # goes the question for the disk password.
    local dir found=
    for dir in $libdirs; do
        if [[ -e ${dracutsysrootdir-}$dir/plymouth/label-freetype.so ]]; then found=1; fi
    done
    if [[ -z $found ]]; then
        dfatal "plymouth-plugin-label is not installed: the boot screen would crash"
        return 1
    fi
}
