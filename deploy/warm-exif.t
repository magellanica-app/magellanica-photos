use strict;
use warnings;
use File::Copy qw(copy);
use File::Temp qw(tempdir);
use FindBin qw($Bin);
use JSON::PP qw(decode_json);
use Test::More;

require "$Bin/warm-exif.pl";
preload();    # As the service reads: with the modules of camera JPEGs already loaded.

sub cli_json {
    my ($path) = @_;
    open my $cli, '-|', 'exiftool', '-config', '', '-n', '-j', $path
        or die "Run ExifTool: $!";
    local $/;
    my $body = <$cli>;
    close $cli or die "ExifTool failed on $path: $?";
    return decode_json($body)->[0];
}

# What a forked parser answers about the file, restricted as the service has it:
# the code for some formats is only loaded then.
sub parsed {
    my ($path, $extension) = @_;
    open my $input, '<:raw', $path or die "Open $path: $!";
    pipe(my $result, my $output) or die "Pipe: $!";
    my $pid = fork() // die "Fork: $!";
    if (!$pid) {
        close $result;
        restrict_parser();
        my $body = file_json($input, $extension);
        POSIX::_exit(defined $body && print($output $body) && close($output) ? 0 : 1);
    }
    close $output;
    local $/;
    my $body = <$result>;
    waitpid($pid, 0);
    return $? == 0 ? $body : undef;
}

sub check_file {
    my ($path, $name) = @_;
    my ($extension) = $path =~ /\.([^.\/]+)$/;
    my $body = parsed($path, $extension);
    ok(defined $body, "$name was read") or return;
    my $actual = decode_json($body)->[0];
    my $expected = cli_json($path);
    my @file_tags = qw(SourceFile Directory FileName FileAccessDate);
    delete @$actual{@file_tags};
    delete @$expected{@file_tags};
    # Test::More compares scalar values as strings. Compare canonical JSON to
    # detect a number, boolean or list accidentally turning into a string.
    my $canonical = JSON::PP->new->canonical->ascii;
    is($canonical->encode($actual), $canonical->encode($expected), "$name matches CLI JSON");
}

my $fixtures = "$Bin/../backend/internal/media/testdata";
my @files = sort glob "$fixtures/*.{jpg,png,webp,heic,dng,mp4,mov}";
for my $path (@files) {
    my ($name) = $path =~ m{([^/]+)$};
    check_file($path, $name);
}

my $temp = tempdir(CLEANUP => 1);
my $tagged = "$temp/tagged.jpg";
copy("$fixtures/rotated.jpg", $tagged) or die "Copy fixture: $!";
system('exiftool', '-config', '', '-q', '-overwrite_original',
    '-XMP-dc:Title=Grüße 東京', '-XMP-dc:Subject=first', '-XMP-dc:Subject+=second',
    '-EXIF:DateTimeOriginal=2026:12:05 12:34:56', $tagged) == 0
    or die "Write fixture tags: $?";
check_file($tagged, 'JPEG with Unicode, XMP list and capture date');

# A bare TIFF, which the RAW files of some cameras look like: only the extension
# tells which of them it is.
my $tiff = pack('a2 v V v', 'II', 42, 8, 2)
    . pack('v v V V', 0x100, 4, 1, 64) . pack('v v V V', 0x101, 4, 1, 48) . pack('V', 0);
for my $extension (qw(ARW NEF srw tif)) {
    my $path = "$temp/bare.$extension";
    open my $out, '>:raw', $path or die "Write $path: $!";
    print {$out} $tiff;
    close $out or die "Close $path: $!";
    check_file($path, "a TIFF called .$extension");
}
isnt(decode_json(parsed("$temp/bare.ARW", ''))->[0]{FileType},
    cli_json("$temp/bare.ARW")->{FileType}, 'the type of a bare TIFF depends on the extension');

my $unknown = "$temp/unknown.bin";
open my $out, '>:raw', $unknown or die "Write $unknown: $!";
print {$out} "\x00\x01\x02\x03" x 64;
close $out or die "Close $unknown: $!";
ok(!defined parsed($unknown, 'bin'), 'a file ExifTool cannot read is left to the fallback');

# What a restricted parser must not do. Run in a child, as the filter stays.
require 'syscall.ph';
my $parent = $$;
my $child = fork() // die "Fork: $!";
if (!$child) {
    restrict_parser();
    my $refused = sub { my ($result) = @_; $result == -1 && $!{EPERM} };
    my @failed;
    push @failed, 'fork' unless !defined(fork()) && $!{EPERM};
    push @failed, 'exec' if system('/bin/true') == 0;
    push @failed, 'socket' unless $refused->(syscall(&SYS_socket, 1, 1, 0));
    push @failed, 'kill' unless $refused->(syscall(&SYS_kill, $parent, 0));
    push @failed, 'tgkill' unless $refused->(syscall(&SYS_tgkill, $parent, $parent, 0));
    push @failed, 'prlimit' unless $refused->(syscall(&SYS_prlimit64, $parent, 7, 0, 0));
    push @failed, 'own prlimit' unless syscall(&SYS_prlimit64, 0, 7, 0, 0) == 0;
    push @failed, 'own tgkill' unless syscall(&SYS_tgkill, $$, $$, 0) == 0;
    print STDERR "restriction: @failed\n" if @failed;
    POSIX::_exit(@failed ? 1 : 0);
}
waitpid($child, 0);
is($?, 0, 'a restricted parser starts no process and reaches no other one');

done_testing;
