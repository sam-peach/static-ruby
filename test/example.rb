# Example Ruby file for static analysis testing

# @type [String]
$global_config = "production"

class User
  # @param name [String]
  # @param age [Integer]
  # @return [void]
  def initialize(name, age)
    @name = name
    @age = age
  end

  # @return [String]
  def greeting
    "Hello, #{@name}!"
  end

  # @param user [User, nil]
  # @return [String]
  def greet_other(user)
    # This should trigger a nil safety warning
    user.greeting
  end

  # @param user [User, nil]
  # @return [String]
  def safe_greet(user)
    # Safe navigation - no warning expected
    user&.greeting || "Hello, stranger!"
  end
end

# @param x [Integer]
# @param y [Integer]
# @return [Integer]
def add(x, y)
  x + y
end

# Type mismatch example
result = add("hello", 42)
