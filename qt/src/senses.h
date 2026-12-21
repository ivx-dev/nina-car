// senses.h: what her face takes from this machine's sound (the user, 2026-12-21: lip sync, and "gazing towards the
// speaker"), read by the Qt app itself through PulseAudio's parec, in memory only: nothing kept, nothing sent.
//
//   her voice's loudness as it plays: the default sink's monitor while she speaks (her canceller's sink is the
//   default while it is loaded), 0..1 every 20 ms: her mouth opens by it instead of at random;
//   where the person speaking is: the delay between the microphone's two channels (GCC-PHAT, the cross-spectrum
//   whitened, its peak), while an utterance of theirs is open: -1 to their left as one faces the screen, 1 right.
//
// Without parec, or a microphone of one channel: nothing (her mouth at random, her head's own drift).
#pragma once
#include <QObject>
#include <QProcess>
#include <QString>
#include <complex>
#include <vector>

class Senses : public QObject {
  Q_OBJECT
public:
  Q_PROPERTY(bool live READ live CONSTANT) // parec here: her face takes its senses
  explicit Senses(QObject *parent = nullptr);
  ~Senses() override;
  static bool available(); // parec here
  bool live() const { return available(); }
  // the microphone's own source (two channels: her canceller's master), and the delay that is straight to one side
  // (samples at 48 kHz: the channels' spacing; 8 ~ 6 cm)
  void setMic(const QString &source, double sideLag = 8) { mic_ = source; sideLag_ = sideLag; }
  Q_INVOKABLE void speaking(bool on);  // her voice playing: its loudness read
  Q_INVOKABLE void listening(bool on); // a person's utterance open: where they are read

  // level: a block of 16-bit samples' loudness, 0 (-50 dBFS and under) .. 1 (-12 dBFS and over)
  static double level(const qint16 *s, int n);
  // Direction: GCC-PHAT over blocks of two channels (interleaved, 48 kHz): the cross-spectra whitened and summed
  // (the older fading), its peak's lag in samples, interpolated; < 0: the left channel first
  class Direction {
  public:
    explicit Direction(int block = 2048, int maxLag = 16);
    // add: one block (block frames, interleaved L R); false: too quiet to tell (under 3x the floor kept)
    bool add(const qint16 *lr);
    double lag() const; // the summed cross-correlation's peak, -maxLag..maxLag
    bool known() const { return blocks_ > 0; }
    void reset();
  private:
    int n_, maxLag_, blocks_ = 0;
    double floor_ = -1;
    std::vector<std::complex<double>> sum_;
  };
  static void fft(std::vector<std::complex<double>> &a, bool inverse);

signals:
  void voice(double level);  // 0..1, every 20 ms while she speaks
  void heard(double x);      // -1..1: where the person speaking is (left .. right, as one faces the screen)

private:
  QString mic_;
  double sideLag_ = 8;
  QProcess out_, in_;
  QByteArray outBuf_, inBuf_;
  Direction dir_;
  void start(QProcess &p, const QStringList &args);
  void stop(QProcess &p);
};
