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

sub check_jpeg {
    my ($path, $name) = @_;
    open my $input, '<:raw', $path or die "Open $path: $!";
    my $body = jpeg_json($input);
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
for my $path (sort glob "$fixtures/*.jpg") {
    my ($name) = $path =~ m{([^/]+)$};
    check_jpeg($path, $name);
}

my $temp = tempdir(CLEANUP => 1);
my $tagged = "$temp/tagged.jpg";
copy("$fixtures/rotated.jpg", $tagged) or die "Copy fixture: $!";
system('exiftool', '-config', '', '-q', '-overwrite_original',
    '-XMP-dc:Title=Grüße 東京', '-XMP-dc:Subject=first', '-XMP-dc:Subject+=second',
    '-EXIF:DateTimeOriginal=2026:12:05 12:34:56', $tagged) == 0
    or die "Write fixture tags: $?";
check_jpeg($tagged, 'JPEG with Unicode, XMP list and capture date');

open my $invalid, '<:raw', "$Bin/warm-exif.pl" or die "Open invalid fixture: $!";
ok(!defined jpeg_json($invalid), 'a non-JPEG is rejected for fallback');

done_testing;
