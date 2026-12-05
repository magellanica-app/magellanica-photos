use strict;
use warnings;
use Config qw(%Config);
use Encode qw(decode);
use IO::Select;
use IO::Socket::UNIX;
use JSON::PP ();
use POSIX qw(_exit WNOHANG);
use Socket qw(SCM_RIGHTS SOL_SOCKET MSG_CTRUNC MSG_TRUNC);
use Time::HiRes qw(clock_gettime CLOCK_MONOTONIC sleep);
BEGIN { $Image::ExifTool::configFile = ''; }
use Image::ExifTool;
use Image::ExifTool::XMP ();

use constant MSG_CMSG_CLOEXEC => 0x40000000;

require 'syscall.ph';
my $control;
my $json = JSON::PP->new->utf8->allow_nonref;

sub json_string {
    my ($text) = @_;
    $text =~ tr/\0//d;
    Image::ExifTool::XMP::FixUTF8(\$text);
    return $json->encode(decode('UTF-8', $text));
}

# Keep the types and binary placeholders of exiftool -n -j. In particular,
# ValueConv often returns numeric text, while IDs with leading zeros stay text.
sub json_value {
    my ($value) = @_;
    return 'null' unless defined $value;
    if (ref $value eq 'ARRAY') {
        return '[' . join(',', map { json_value($_) } @$value) . ']';
    }
    if (ref $value eq 'HASH') {
        return '{' . join(',', map { json_string($_) . ':' . json_value($value->{$_}) } keys %$value) . '}';
    }
    if (ref $value eq 'SCALAR') {
        my $description = $$value =~ /^Binary data [0-9]+ bytes$/
            ? $$value : 'Binary data ' . length($$value) . ' bytes';
        return json_string("($description, use -b option to extract)");
    }
    die 'Unexpected ExifTool value' if ref $value;
    return lc($value) if $value =~ /\A(?:true|false)\z/i;
    return $value if $value =~ /\A-?(?:[0-9]|[1-9][0-9]{1,14})(?:\.[0-9]{1,16})?(?:e[-+]?[0-9]{1,3})?\z/i;
    return json_string($value);
}

# The extension of a file's name, as the replica sends it: eight bytes, padded
# with NUL. Letters and digits only, as ExifTool reads some other names as more
# than a name.
use constant EXTENSION_LENGTH => 8;

# What exiftool -n -j says about the open file, whose name ends in $extension.
# ExifTool tells some formats built on TIFF, as the RAW files of some cameras,
# only by that. A descriptor has no name, so the object is given one, as
# ImageInfo would take from a path, and no file is opened by it.
sub file_json {
    my ($input, $extension) = @_;
    my $tool = Image::ExifTool->new;
    $tool->Options(Charset => 'UTF8', Duplicates => 0, List => 1, PrintConv => 0);
    $tool->{FILENAME} = length $extension ? "original.$extension" : '';
    $tool->{RAF} = File::RandomAccess->new($input);
    $tool->ExtractInfo();
    my $info = $tool->GetInfo();
    return unless defined $info->{FileType} && !exists $info->{Error};
    $info->{SourceFile} = '-';
    return '[' . json_value($info) . "]\n";
}

sub pointer {
    return unpack('J', pack('P', ${$_[0]}));
}

sub receive {
    my $data = "\0";
    my $ancillary = "\0" x 24;
    # Linux LP64 iovec, msghdr and cmsghdr. Each buffer is held in its
    # lexical scalar for the duration of the syscall.
    my $iovec = pack('J J', pointer(\$data), 1);
    my $header = pack('J I x4 J J J J I x4',
        0, 0, pointer(\$iovec), 1, pointer(\$ancillary), length($ancillary), 0);
    my $read = syscall(&SYS_recvmsg, fileno($control), $header, MSG_CMSG_CLOEXEC);
    die "recvmsg: $!" if $read == -1;
    return unless $read;
    my (undef, undef, undef, undef, undef, $control_size, $flags) =
        unpack('J I x4 J J J J I x4', $header);
    my ($length, $level, $type, $fd) = unpack('J i i i', $ancillary);
    die 'Expected exactly one descriptor'
        if $flags & (MSG_CTRUNC | MSG_TRUNC) || $control_size != 24
        || $length != 20 || $level != SOL_SOCKET || $type != SCM_RIGHTS;
    open my $input, '<&=', $fd or die "Adopt descriptor: $!";
    die 'Expected regular file' unless -f $input;
    return ($data, $input);
}

# End the child of a file, which can start no other process, and wait for it,
# unless that was done.
sub finish {
    my ($pid) = @_;
    kill 'KILL', $pid;
    waitpid($pid, 0) == $pid or die "Reap: $!";
}

# ExifTool loads the code for a kind of metadata when a file first needs it. A
# forked parser would load it again for every file, so the parent loads what
# camera JPEGs use. A module missing here only costs time in each child.
sub preload {
    require Digest::MD5;
    require "Image/ExifTool/$_" for qw(
        Writer.pl XMP2.pl Charset.pm Fixup.pm Import.pm TagLookup.pm Trailer.pm
        JPEG.pm JSON.pm CBOR.pm PLIST.pm ICC_Profile.pm IPTC.pm Photoshop.pm
        MWG.pm Jpeg2000.pm
        Apple.pm Canon.pm CanonCustom.pm CanonVRD.pm Casio.pm DJI.pm FLIR.pm
        FujiFilm.pm GoPro.pm Kodak.pm Microsoft.pm Minolta.pm Motorola.pm
        Nikon.pm NikonCapture.pm NikonCustom.pm Olympus.pm Panasonic.pm
        Pentax.pm Ricoh.pm Samsung.pm Sigma.pm Sony.pm
    );
}

# The system calls of this architecture that a forked parser has no use for, with
# their errors. A number syscall.ph does not name is the same on both.
sub denied_calls {
    my $arch = shift;
    my %denied = map { $_ => 1 } (&SYS_socket, &SYS_socketpair, &SYS_connect,
        &SYS_io_uring_setup, &SYS_execve, &SYS_clone,
        # Other processes: signals, limits and scheduling would reach past this file.
        &SYS_kill, &SYS_tkill, &SYS_rt_sigqueueinfo, &SYS_rt_tgsigqueueinfo,
        &SYS_setpriority, &SYS_ioprio_set, &SYS_sched_setaffinity,
        &SYS_sched_setparam, &SYS_sched_setscheduler);
    $denied{424} = 1;                                          # pidfd_send_signal
    $denied{438} = 1;                                          # pidfd_getfd
    if ($arch eq 'x86_64') {
        $denied{$_} = 1 for 57, 58, 314, 322;                  # fork, vfork, sched_setattr, execveat
    } else {
        $denied{$_} = 1 for 274, 281;                          # sched_setattr, execveat
    }
    return sort { $a <=> $b } keys %denied;
}

sub architecture {
    my ($arch) = $Config{archname} =~ /^(x86_64|aarch64)-linux/;
    return $arch;
}

# Restrict only the forked parser. It has no sockets after closing inherited
# descriptors. Deny creating or connecting sockets, starting processes, reaching
# other processes, and alternate syscall ABIs.
sub restrict_parser {
    my $arch = architecture() or die 'Unsupported architecture';
    my $load = 0x20;
    my $jump_equal = 0x15;
    my $jump_set = 0x45;
    my $return = 0x06;
    my $kill = 0x80000000;
    my $deny = 0x00050001;
    my $allow = 0x7fff0000;
    my @filter = (
        [$load,       0, 0, 4],           # seccomp_data.arch
        # AUDIT_ARCH_X86_64 or AUDIT_ARCH_AARCH64
        [$jump_equal, 1, 0, $arch eq 'x86_64' ? 0xc000003e : 0xc00000b7],
        [$return,     0, 0, $kill],
        [$load,       0, 0, 0],           # seccomp_data.nr
    );
    push @filter, [$jump_set, 0, 1, 0x40000000], [$return, 0, 0, $kill]    # x32 syscall bit
        if $arch eq 'x86_64';
    # clone3 hides its flags: as if the kernel lacked it.
    push @filter, [$jump_equal, 0, 1, 435], [$return, 0, 0, 0x00050000 | 38];
    for my $nr (denied_calls($arch)) {
        push @filter, [$jump_equal, 0, 1, $nr], [$return, 0, 0, $deny];
    }
    # tgkill and prlimit64 only on this process itself.
    for my $call ([&SYS_tgkill, $$], [&SYS_prlimit64, 0, $$]) {
        my ($nr, @own) = @$call;
        push @filter, [$jump_equal, 0, @own + 3, $nr], [$load, 0, 0, 16];    # args[0]
        push @filter, [$jump_equal, @own - $_, 0, $own[$_]] for 0 .. $#own;
        push @filter, [$return, 0, 0, $deny], [$return, 0, 0, $allow];
    }
    push @filter, [$return, 0, 0, $allow];
    my $instructions = join '', map { pack('S C C L', @$_) } @filter;
    my $program = pack('S x6 J', scalar(@filter), pointer(\$instructions));
    syscall(&SYS_prctl, 38, 1, 0, 0, 0) == 0 or die "PR_SET_NO_NEW_PRIVS: $!";
    syscall(&SYS_prctl, 22, 2, $program, 0, 0) == 0 or die "PR_SET_SECCOMP: $!";
}

# The extension that follows the command.
sub extension {
    my $field = '';
    while (length $field < EXTENSION_LENGTH) {
        sysread($control, $field, EXTENSION_LENGTH - length $field, length $field)
            or die 'Short task';
    }
    my ($extension) = $field =~ /\A([A-Za-z0-9]*)\0*\z/ or die 'Invalid extension';
    return $extension;
}

sub task {
    my ($command, $input) = @_;
    die 'Invalid task command' unless $command eq 'F';
    my $extension = extension();
    pipe(my $result, my $output) or die "Pipe: $!";
    my $pid = fork();
    die "Fork: $!" unless defined $pid;
    if ($pid == 0) {
        close $control;
        close $result;
        open STDIN, '<&', $input or die "Task input: $!";
        close $input;
        open STDOUT, '>&', $output or die "Task output: $!";
        close $output;
        open STDERR, '>', '/dev/null' or die "Task stderr: $!";
        opendir my $fds, '/proc/self/fd' or die "Open descriptor directory: $!";
        my @fds = grep { /^\d+$/ && $_ > 2 } readdir $fds;
        closedir $fds;
        POSIX::close($_) for @fds;
        restrict_parser();
        my $body = file_json(\*STDIN, $extension);
        _exit(125) unless defined $body && print(STDOUT $body) && STDOUT->flush;
        _exit(0);
    }
    close $input;
    close $output;
    print {$control} "START\n" or die "Send start: $!";
    my $watch = IO::Select->new($result, $control);
    my $body = '';
    my $outcome = 'OK';
    my $deadline = clock_gettime(CLOCK_MONOTONIC) + 5;
    READ: while (1) {
        my $remaining = $deadline - clock_gettime(CLOCK_MONOTONIC);
        if ($remaining <= 0) {
            $outcome = 'TIMEOUT';
            last;
        }
        for my $ready ($watch->can_read($remaining)) {
            if ($ready == $control) {
                my $count = sysread($control, my $cancel, 1);
                $outcome = !$count ? 'EOF' : 'PROTOCOL';
                last READ;
            }
            my $count = sysread($result, my $chunk, 65536);
            if (!defined $count || length($body) + $count > 4 * 1024 * 1024) {
                $outcome = 'OUTPUT';
                last READ;
            }
            last READ unless $count;
            $body .= $chunk;
        }
    }
    close $result;
    my $status;
    my $ended = 0;
    if ($outcome eq 'OK') {
        while (waitpid($pid, WNOHANG) == 0) {
            if (clock_gettime(CLOCK_MONOTONIC) >= $deadline) {
                $outcome = 'TIMEOUT';
                last;
            }
            sleep(0.001);
        }
        ($status, $ended) = ($?, 1) if $outcome eq 'OK';
    }
    finish($pid) unless $ended;
    return 0 if $outcome eq 'EOF' || $outcome eq 'PROTOCOL';
    $outcome = 'FAILED' if $outcome eq 'OK' && $status != 0;
    $body = '' if $outcome ne 'OK';
    print {$control} "$outcome ", length($body), "\n", $body or die "Send result: $!";
    return 1;
}

# Serves the replica of the media service that started it, whose connection is
# file 3.
sub run {
    die "Requires Linux on x86_64 or aarch64\n" unless $^O eq 'linux' && architecture();
    my @warm = @_;
    die "Usage: perl warm-exif.pl TRUSTED_WARM_FILE ...\n" unless @warm;
    # When memory runs out, this process and its children go before the replica.
    # Written while the process is not yet hidden, which it could not be after.
    if (open my $score, '>', '/proc/self/oom_score_adj') {
        print {$score} "1000\n";
        close $score;
    }
    syscall(&SYS_prctl, 4, 0, 0, 0, 0) == 0 or die "PR_SET_DUMPABLE: $!";
    $SIG{PIPE} = 'IGNORE';
    %ENV = (PATH => '/usr/bin:/bin', HOME => '/nonexistent', LC_ALL => 'C',
        TMPDIR => $ENV{TMPDIR} // '/var/tmp');
    chdir '/';
    preload();
    for my $path (@warm) {
        open my $input, '<:raw', $path or die "Cannot preload $path: $!";
        die "Cannot preload $path" unless defined file_json($input, 'jpg');
    }
    $control = IO::Socket::UNIX->new_from_fd(3, 'r+') or die "Connection: $!";
    $control->autoflush(1);
    print {$control} "READY\n" or die "Send ready: $!";
    while (my ($command, $input) = receive()) {
        last unless task($command, $input);
    }
}

run(@ARGV) unless caller;
1;
